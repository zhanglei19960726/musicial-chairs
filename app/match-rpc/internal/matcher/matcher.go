package matcher

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	ccmd "musical-chairs/pkg/cmd"
	"musical-chairs/pkg/gameconf"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/push"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/pkg/redisx"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type GameCaller interface {
	CreateRoom(req protocol.CreateRoomReq) (*protocol.RoomCreatedData, error)
	CreateLobby(player protocol.PlayerInfo, cfg protocol.RoomConfig) (*protocol.RoomUpdateData, error)
	JoinRoom(roomID string, player protocol.PlayerInfo) (*protocol.RoomUpdateData, error)
	FillBots(roomID string, bots []protocol.PlayerInfo) (*protocol.RoomUpdateData, error)
	LobbyState(roomID string) (*protocol.RoomUpdateData, error)
	FindWaitingLobby() (*protocol.RoomUpdateData, error)
}

type Matcher struct {
	rdb  *redis.Redis
	conf *gameconf.Store
	push *push.Publisher
	game GameCaller
	stop chan struct{}

	// 本进程内合并凑房触发，避免 5 个 Enqueue 同时抢 Redis 锁空转
	formMu     sync.Mutex
	formBusy   bool
	formWanted bool
}

func New(rdb *redis.Redis, conf *gameconf.Store, pub *push.Publisher, game GameCaller) *Matcher {
	m := &Matcher{rdb: rdb, conf: conf, push: pub, game: game, stop: make(chan struct{})}
	go m.loop()
	return m
}

func (m *Matcher) Stop() { close(m.stop) }

func (m *Matcher) loop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			m.scheduleForm()
		}
	}
}

// scheduleForm 合并并发触发：已有凑房在跑则只记一笔“还要再跑”，避免相互抢锁空返回。
func (m *Matcher) scheduleForm() {
	m.formMu.Lock()
	if m.formBusy {
		m.formWanted = true
		m.formMu.Unlock()
		return
	}
	m.formBusy = true
	m.formMu.Unlock()
	go m.runFormWorker()
}

func (m *Matcher) runFormWorker() {
	for {
		_ = m.TryFormRoom()
		m.formMu.Lock()
		if m.formWanted {
			m.formWanted = false
			m.formMu.Unlock()
			continue
		}
		m.formBusy = false
		m.formMu.Unlock()
		return
	}
}

func (m *Matcher) Enqueue(player protocol.PlayerInfo) error {
	if roomID, _ := redisstore.GetPlayerRoom(m.rdb, player.PlayerID); roomID != "" {
		data, err := m.game.LobbyState(roomID)
		if err == nil && data != nil {
			m.clearMatching(player)
			m.pushLobbyJoined(player.PlayerID, data)
			m.notifyPlayerLobby(player.PlayerID, data)
			log.Printf("[match] player %s already in room %s", player.PlayerID, roomID)
			return fmt.Errorf("already in room")
		}
		if isRoomNotFound(err) {
			_ = redisstore.DelPlayerRoom(m.rdb, player.PlayerID)
		} else if err != nil {
			log.Printf("[match] lobby state for %s: %v", roomID, err)
			return fmt.Errorf("already in room")
		}
	}
	_, exists, err := redisx.ZScoreInt(m.rdb, redisx.KeyMatchWait, player.PlayerID)
	if err != nil {
		return err
	}
	if exists {
		m.reconcileMatchQueue()
		_, exists, err = redisx.ZScoreInt(m.rdb, redisx.KeyMatchWait, player.PlayerID)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("already matching")
		}
	}
	raw, err := redisstore.MarshalPlayerInfo(player)
	if err != nil {
		return err
	}
	if _, err := m.rdb.Lpush(redisx.KeyMatchQueue, raw); err != nil {
		return err
	}
	_ = redisx.ZAddNow(m.rdb, redisx.KeyMatchWait, player.PlayerID)
	m.notifyQueue()
	m.scheduleForm()
	return nil
}

func (m *Matcher) Cancel(player protocol.PlayerInfo) error {
	m.clearMatching(player)
	m.notifyQueue()
	return nil
}

func (m *Matcher) clearMatching(player protocol.PlayerInfo) {
	if player.Nickname == "" && player.PlayerID != "" {
		if char, err := redisstore.GetCharacter(m.rdb, player.PlayerID); err == nil && char != nil {
			player.Nickname = char.Nickname
			player.Avatar = char.Avatar
		}
	}
	raw, _ := redisstore.MarshalPlayerInfo(player)
	_, _ = m.rdb.Lrem(redisx.KeyMatchQueue, 0, raw)
	_, _ = m.rdb.Zrem(redisx.KeyMatchWait, player.PlayerID)
}

func (m *Matcher) notifyQueue() {
	cfg := m.conf.Get()
	n, _ := m.rdb.Zcard(redisx.KeyMatchWait)
	ids, _ := m.rdb.Zrange(redisx.KeyMatchWait, 0, -1)
	raw, _ := json.Marshal(protocol.MatchUpdateData{Current: n, Target: cfg.RoomSize})
	env := protocol.Envelope{Cmd: ccmd.MatchUpdate, Data: raw, Code: 0, Msg: "ok"}
	m.push.ToPlayers(ids, env)
}

func (m *Matcher) roomConfig(cfg gameconf.GameConfig) protocol.RoomConfig {
	return protocol.RoomConfig{
		RoomSize:          cfg.RoomSize,
		RoundCountdownSec: cfg.RoundCountdownSec,
		GrabWindowSec:     cfg.GrabWindowSec,
		BotGrabDelayMs:    cfg.BotGrabDelayMs,
	}
}

func (m *Matcher) popNextPlayer() *protocol.PlayerInfo {
	for {
		raw, err := m.rdb.Rpop(redisx.KeyMatchQueue)
		if err == redis.Nil || raw == "" {
			return nil
		}
		if err != nil {
			return nil
		}
		var p protocol.PlayerInfo
		if p, err = redisstore.UnmarshalPlayerInfo(raw); err != nil {
			continue
		}
		_, exists, err := redisx.ZScoreInt(m.rdb, redisx.KeyMatchWait, p.PlayerID)
		if err != nil || !exists {
			continue
		}
		if roomID, _ := redisstore.GetPlayerRoom(m.rdb, p.PlayerID); roomID != "" {
			_, _ = m.rdb.Zrem(redisx.KeyMatchWait, p.PlayerID)
			continue
		}
		_, _ = m.rdb.Zrem(redisx.KeyMatchWait, p.PlayerID)
		return &p
	}
}

func (m *Matcher) TryFormRoom() error {
	const (
		maxLockRetry = 12
		lockBackoff  = 25 * time.Millisecond
	)
	for attempt := 0; attempt < maxLockRetry; attempt++ {
		progress, locked, err := m.tryFormRoomOnce()
		if err != nil {
			return err
		}
		if !locked {
			time.Sleep(lockBackoff)
			continue
		}
		// 持锁跑完一轮后若队列仍有人，立刻再抢锁开下一房（第 5 人不必等 1s tick）
		waiting, _ := m.rdb.Zcard(redisx.KeyMatchWait)
		if waiting == 0 || !progress {
			return nil
		}
	}
	return nil
}

// tryFormRoomOnce 抢 form_lock，尽量在一次持锁内开完当前能开的房（多局连开）。
// locked=false 表示未抢到锁；progress=true 表示本轮至少开过一房或往大厅塞过人。
func (m *Matcher) tryFormRoomOnce() (progress bool, locked bool, err error) {
	m.reconcileMatchQueue()

	lockVal := uuid.NewString()
	lockRaw, err := redisstore.MarshalLockToken(lockVal)
	if err != nil {
		return false, false, err
	}
	ok, err := redisx.TryLock(m.rdb, redisx.KeyMatchLock, lockRaw, 10*time.Second)
	if err != nil {
		return false, false, err
	}
	if !ok {
		return false, false, nil
	}
	defer func() { _ = redisx.Unlock(m.rdb, redisx.KeyMatchLock, lockRaw) }()

	cfg := m.conf.Get()
	rcfg := m.roomConfig(cfg)
	need := cfg.RoomSize

	// 满员真人：可连开多局（5 人 → 先开 4 人房，再处理第 5 人）
	for {
		waiting, err := m.rdb.Zcard(redisx.KeyMatchWait)
		if err != nil {
			return progress, true, err
		}
		if waiting < need {
			break
		}
		var players []protocol.PlayerInfo
		for len(players) < need {
			p := m.popNextPlayer()
			if p == nil {
				break
			}
			players = append(players, *p)
		}
		if len(players) < need {
			m.requeue(players)
			break
		}
		if err := m.startFullRoom(players, rcfg, false); err != nil {
			return progress, true, err
		}
		progress = true
	}

	waiting, err := m.rdb.Zcard(redisx.KeyMatchWait)
	if err != nil {
		return progress, true, err
	}
	lobbyID, _ := redisstore.GetLobbyRoom(m.rdb)
	if waiting == 0 && lobbyID == "" {
		return progress, true, nil
	}

	if waiting > 0 {
		before := waiting
		if err := m.drainToLobby(rcfg); err != nil {
			return progress, true, err
		}
		after, _ := m.rdb.Zcard(redisx.KeyMatchWait)
		if after < before {
			progress = true
		}
	}

	lobbyID, _ = redisstore.GetLobbyRoom(m.rdb)
	if lobbyID == "" && cfg.FillBots {
		lobbyID = m.recoverLobbyID()
	}
	if lobbyID != "" && cfg.FillBots {
		if err := m.tryGradualBots(need); err != nil {
			return progress, true, err
		}
	}
	return progress, true, nil
}

func (m *Matcher) lobbyWaitExpired(cfg gameconf.GameConfig) bool {
	since, ok, err := redisstore.GetLobbySince(m.rdb)
	if err != nil || !ok {
		return true
	}
	return time.Now().Unix()-since >= int64(cfg.BotFillAfterSec)
}

func (m *Matcher) startFullRoom(players []protocol.PlayerInfo, rcfg protocol.RoomConfig, withBots bool) error {
	req := protocol.CreateRoomReq{Players: players, Config: rcfg}
	out, err := m.game.CreateRoom(req)
	if err != nil {
		log.Printf("[match] CreateRoom failed: %v", err)
		var reals []protocol.PlayerInfo
		for _, p := range players {
			if !p.IsBot {
				reals = append(reals, p)
			}
		}
		m.requeue(reals)
		return err
	}
	m.pushRoomFormed(&protocol.RoomUpdateData{
		RoomID: out.RoomID, Players: players, Current: len(players), Target: rcfg.RoomSize,
	}, withBots)
	log.Printf("[match] room created %s players=%d bots=%v", out.RoomID, len(players), withBots)
	return nil
}

func (m *Matcher) tryGradualBots(need int) error {
	lobbyID, _ := redisstore.GetLobbyRoom(m.rdb)
	if lobbyID == "" {
		lobbyID = m.recoverLobbyID()
	}
	if lobbyID == "" {
		return nil
	}
	last, err := m.game.LobbyState(lobbyID)
	if err != nil {
		if isRoomNotFound(err) {
			m.clearLobbyKeys()
		} else {
			log.Printf("[match] lobby state failed: %v", err)
		}
		return err
	}
	if last.Current >= last.Target {
		return nil
	}

	cfg := m.conf.Get()
	now := time.Now().Unix()
	next, hasNext, _ := redisstore.GetLobbyBotNext(m.rdb)
	if !hasNext {
		if !m.lobbyWaitExpired(cfg) {
			return nil
		}
	} else if now < next {
		return nil
	}

	bot := makeBot(countBots(last.Players))
	data, err := m.game.FillBots(lobbyID, []protocol.PlayerInfo{bot})
	if err != nil {
		log.Printf("[match] add bot failed: %v", err)
		return err
	}

	interval := int64(cfg.BotJoinIntervalSec)
	if interval < 1 {
		interval = 1
	}
	_ = redisstore.SetLobbyBotNext(m.rdb, now+interval, 7200)

	if data.Current >= data.Target {
		_, _ = m.rdb.Del(redisx.KeyMatchLobbyBotNext)
		m.pushRoomFormed(data, true)
		log.Printf("[match] lobby full with gradual bots %s players=%d", lobbyID, data.Current)
	} else {
		log.Printf("[match] bot joined lobby %s players=%d/%d", lobbyID, data.Current, data.Target)
	}
	return nil
}

func (m *Matcher) clearLobbyKeys() {
	redisstore.ClearLobbyKeys(m.rdb)
}

func countBots(players []protocol.PlayerInfo) int {
	n := 0
	for _, p := range players {
		if p.IsBot {
			n++
		}
	}
	return n
}

// drainToLobby moves queued players into a shared lobby room until full.
func (m *Matcher) drainToLobby(rcfg protocol.RoomConfig) error {
	for {
		lobbyID, _ := redisstore.GetLobbyRoom(m.rdb)
		waiting, err := m.rdb.Zcard(redisx.KeyMatchWait)
		if err != nil || waiting == 0 {
			return err
		}
		p := m.popNextPlayer()
		if p == nil {
			m.reconcileMatchQueue()
			return nil
		}
		var data *protocol.RoomUpdateData
		var err2 error
		if lobbyID == "" {
			data, err2 = m.game.CreateLobby(*p, rcfg)
		} else {
			data, err2 = m.joinOrCreateLobby(lobbyID, *p, rcfg)
		}
		if err2 != nil {
			log.Printf("[match] lobby failed: %v", err2)
			m.requeue([]protocol.PlayerInfo{*p})
			return err2
		}
		m.pushLobbyJoined(p.PlayerID, data)
		m.notifyPlayerLobby(p.PlayerID, data)
		m.notifyQueue()
		if data.Current >= data.Target {
			m.pushRoomFormed(data, false)
			lobbyID = ""
			// continue draining if more players queued into next lobby
			waiting, _ = m.rdb.Zcard(redisx.KeyMatchWait)
			if waiting == 0 {
				return nil
			}
		}
	}
}

func (m *Matcher) pushRoomFormed(snap *protocol.RoomUpdateData, filledBot bool) {
	if snap != nil {
		raw, _ := json.Marshal(snap)
		env := protocol.Envelope{Cmd: ccmd.RoomUpdate, Data: raw, Code: 0, Msg: "ok"}
		var realIDs []string
		for _, p := range snap.Players {
			if !p.IsBot {
				realIDs = append(realIDs, p.PlayerID)
			}
		}
		m.push.ToPlayers(realIDs, env)
	}
	target := 0
	if snap != nil {
		target = snap.Target
	}
	raw, _ := json.Marshal(protocol.MatchUpdateData{
		Current: target, Target: target, FilledBot: filledBot,
	})
	env := protocol.Envelope{Cmd: ccmd.MatchUpdate, Data: raw, Code: 0, Msg: "ok"}
	var realIDs []string
	if snap != nil {
		for _, p := range snap.Players {
			if !p.IsBot {
				realIDs = append(realIDs, p.PlayerID)
			}
		}
	}
	m.push.ToPlayers(realIDs, env)
}

func (m *Matcher) requeue(players []protocol.PlayerInfo) {
	for i := len(players) - 1; i >= 0; i-- {
		p := players[i]
		if p.IsBot {
			continue
		}
		raw, err := redisstore.MarshalPlayerInfo(p)
		if err != nil {
			continue
		}
		_, _ = m.rdb.Rpush(redisx.KeyMatchQueue, raw)
		_ = redisx.ZAddNow(m.rdb, redisx.KeyMatchWait, p.PlayerID)
	}
}

func (m *Matcher) joinOrCreateLobby(lobbyID string, player protocol.PlayerInfo, rcfg protocol.RoomConfig) (*protocol.RoomUpdateData, error) {
	curRoom, _ := redisstore.GetPlayerRoom(m.rdb, player.PlayerID)
	if curRoom != "" {
		if curRoom == lobbyID {
			return m.game.LobbyState(lobbyID)
		}
		return m.game.LobbyState(curRoom)
	}
	data, err := m.game.JoinRoom(lobbyID, player)
	if err == nil {
		return data, nil
	}
	msg := err.Error()
	if strings.Contains(msg, "already in room") {
		if curRoom != "" {
			return m.game.LobbyState(curRoom)
		}
		return nil, err
	}
	if strings.Contains(msg, "room not found") || strings.Contains(msg, "not in lobby") {
		_, _ = m.rdb.Del(redisx.KeyMatchLobbyRoom)
		return m.game.CreateLobby(player, rcfg)
	}
	return nil, err
}

func (m *Matcher) notifyPlayerLobby(playerID string, data *protocol.RoomUpdateData) {
	if data == nil {
		return
	}
	raw, _ := json.Marshal(protocol.MatchUpdateData{
		Current: data.Current,
		Target:  data.Target,
	})
	env := protocol.Envelope{Cmd: ccmd.MatchUpdate, Data: raw, Code: 0, Msg: "ok"}
	_ = m.push.ToPlayer(playerID, env)
}

func (m *Matcher) pushLobbyJoined(playerID string, data *protocol.RoomUpdateData) {
	if data == nil {
		return
	}
	stools := data.Current - 1
	if stools < 0 {
		stools = 0
	}
	created := protocol.RoomCreatedData{
		RoomID:  data.RoomID,
		Players: data.Players,
		Stools:  stools,
		Current: data.Current,
		Target:  data.Target,
	}
	raw, _ := json.Marshal(created)
	env := protocol.Envelope{Cmd: ccmd.RoomCreated, Data: raw, Code: 0, Msg: "ok"}
	_ = m.push.ToPlayer(playerID, env)
}

func (m *Matcher) recoverLobbyID() string {
	data, err := m.game.FindWaitingLobby()
	if err != nil || data == nil || data.RoomID == "" {
		return ""
	}
	_ = redisstore.SetLobbyRoom(m.rdb, data.RoomID, 7200)
	since, ok, _ := redisstore.GetLobbySince(m.rdb)
	if !ok {
		_ = redisstore.SetLobbySince(m.rdb, time.Now().Unix(), 7200)
	} else if since == 0 {
		_ = redisstore.SetLobbySince(m.rdb, time.Now().Unix(), 7200)
	}
	log.Printf("[match] recovered lobby %s (%d/%d)", data.RoomID, data.Current, data.Target)
	return data.RoomID
}

func (m *Matcher) reconcileMatchQueue() {
	waiting, _ := m.rdb.Zcard(redisx.KeyMatchWait)
	qlen, _ := m.rdb.Llen(redisx.KeyMatchQueue)
	if waiting == 0 || qlen > 0 {
		return
	}
	ids, _ := m.rdb.Zrange(redisx.KeyMatchWait, 0, -1)
	for _, id := range ids {
		if roomID, _ := redisstore.GetPlayerRoom(m.rdb, id); roomID != "" {
			_, _ = m.rdb.Zrem(redisx.KeyMatchWait, id)
			continue
		}
		char, err := redisstore.GetCharacter(m.rdb, id)
		if err != nil || char == nil {
			_, _ = m.rdb.Zrem(redisx.KeyMatchWait, id)
			continue
		}
		p := protocol.PlayerInfo{
			PlayerID: char.PlayerID,
			Nickname: char.Nickname,
			Avatar:   char.Avatar,
		}
		b, err := redisstore.MarshalPlayerInfo(p)
		if err != nil {
			_, _ = m.rdb.Zrem(redisx.KeyMatchWait, id)
			continue
		}
		_, _ = m.rdb.Lpush(redisx.KeyMatchQueue, b)
	}
}

func isRoomNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "room not found")
}

func makeBot(i int) protocol.PlayerInfo {
	names := []string{"小机灵", "铁皮侠", "电路猫", "螺丝钉", "闪电磁"}
	avatars := []string{"bot1", "bot2", "bot3", "bot4"}
	return protocol.PlayerInfo{
		PlayerID: fmt.Sprintf("bot_%s", uuid.NewString()[:8]),
		Nickname: names[i%len(names)],
		Avatar:   avatars[i%len(avatars)],
		IsBot:    true,
	}
}
