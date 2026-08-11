package room

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	ccmd "musical-chairs/pkg/cmd"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/push"
	"musical-chairs/pkg/rank"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

type Phase string

const (
	PhaseLobby     Phase = "lobby"
	PhaseCountdown Phase = "countdown"
	PhaseGrabbing  Phase = "grabbing"
	PhaseSettle    Phase = "settle"
	PhaseFinished  Phase = "finished"
)

type eventType int

const (
	evTickCountdown eventType = iota
	evStartGrab
	evTickGrabWindow
	evGrab
	evBotGrab
	evSettle
)

type event struct {
	typ      eventType
	playerID string
	stoolID  string
	reply    chan grabResult
}

type grabResult struct {
	ok     bool
	reason string
}

type Player struct {
	Info   protocol.PlayerInfo
	Seated string // stool id
	Alive  bool
}

// TeardownFunc is called after a room finishes and is removed from memory.
type TeardownFunc func(roomID string, realPlayerIDs []string)

type Room struct {
	ID      string
	Cfg     protocol.RoomConfig
	players map[string]*Player
	order   []string
	stools  map[string]string // stool -> player
	phase   Phase
	round   int
	inbox   chan event
	push    *push.Publisher
	mgr     *Manager
	done    chan struct{}
	once    sync.Once
	mu      sync.Mutex
}

type Manager struct {
	mu       sync.RWMutex
	rooms    map[string]*Room
	push     *push.Publisher
	node     string
	redis    *redis.Redis
	teardown TeardownFunc
}

func NewManager(p *push.Publisher, node string, rdb *redis.Redis, td TeardownFunc) *Manager {
	return &Manager{rooms: make(map[string]*Room), push: p, node: node, redis: rdb, teardown: td}
}

func (m *Manager) register(r *Room) {
	m.mu.Lock()
	m.rooms[r.ID] = r
	m.mu.Unlock()
}

func (m *Manager) newRoom(roomID string, players []protocol.PlayerInfo, cfg protocol.RoomConfig, phase Phase) *Room {
	r := &Room{
		ID:      roomID,
		Cfg:     cfg,
		players: make(map[string]*Player),
		stools:  make(map[string]string),
		phase:   phase,
		round:   1,
		inbox:   make(chan event, 128),
		push:    m.push,
		mgr:     m,
		done:    make(chan struct{}),
	}
	for _, p := range players {
		r.players[p.PlayerID] = &Player{Info: p, Alive: true}
		r.order = append(r.order, p.PlayerID)
	}
	m.register(r)
	go r.loop()
	return r
}

// CreateLobby opens a room waiting for more players.
func (m *Manager) CreateLobby(roomID string, players []protocol.PlayerInfo, cfg protocol.RoomConfig) *Room {
	if len(players) == 0 {
		return nil
	}
	r := m.newRoom(roomID, players, cfg, PhaseLobby)
	r.pushLobbyState(true)
	r.tryStartIfFull()
	return r
}

// CreateAndStart starts a full room; skipCountdown when all seats are real players.
func (m *Manager) CreateAndStart(roomID string, players []protocol.PlayerInfo, cfg protocol.RoomConfig, skipCountdown bool) *Room {
	r := m.newRoom(roomID, players, cfg, PhaseCountdown)
	r.broadcast(ccmd.RoomCreated, protocol.RoomCreatedData{
		RoomID:  r.ID,
		Players: r.playerInfos(),
		Stools:  r.stoolCount(),
	})
	if skipCountdown {
		r.beginRound(true)
	} else {
		r.scheduleCountdown()
	}
	return r
}

func (m *Manager) Get(id string) *Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rooms[id]
}

func (m *Manager) FindOpenLobby() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for id, r := range m.rooms {
		r.mu.Lock()
		open := r.phase == PhaseLobby && len(r.players) < r.Cfg.RoomSize
		r.mu.Unlock()
		if open {
			return id
		}
	}
	return ""
}

func (m *Manager) Remove(id string) {
	m.mu.Lock()
	if r, ok := m.rooms[id]; ok {
		r.close()
		delete(m.rooms, id)
	}
	m.mu.Unlock()
}

// Destroy removes the room from memory and runs teardown hooks (Redis cleanup).
func (m *Manager) Destroy(roomID string, realPlayerIDs []string) {
	m.finishRoom(roomID, realPlayerIDs)
}

func (m *Manager) finishRoom(roomID string, realPlayerIDs []string) {
	m.mu.Lock()
	if r, ok := m.rooms[roomID]; ok {
		r.close()
		delete(m.rooms, roomID)
	}
	m.mu.Unlock()
	if m.teardown != nil {
		m.teardown(roomID, realPlayerIDs)
	}
}

func (r *Room) close() {
	r.once.Do(func() { close(r.done) })
}

func (r *Room) Join(player protocol.PlayerInfo) error {
	r.mu.Lock()
	if r.phase != PhaseLobby {
		r.mu.Unlock()
		return fmt.Errorf("not in lobby")
	}
	if _, ok := r.players[player.PlayerID]; ok {
		r.mu.Unlock()
		return fmt.Errorf("already in room")
	}
	if len(r.players) >= r.Cfg.RoomSize {
		r.mu.Unlock()
		return fmt.Errorf("room full")
	}
	r.players[player.PlayerID] = &Player{Info: player, Alive: true}
	r.order = append(r.order, player.PlayerID)
	data := r.roomUpdateDataLocked()
	stools := r.stoolCountLocked()
	shouldStart := len(r.players) >= r.Cfg.RoomSize
	immediate := false
	if shouldStart {
		immediate = r.allRealPlayersFullLocked()
		r.phase = PhaseCountdown
	}
	r.mu.Unlock()

	r.sendLobbyPushForJoin(player.PlayerID, data, stools)
	if shouldStart {
		r.beginRound(immediate)
	}
	return nil
}

func (r *Room) sendLobbyPushForJoin(joinerID string, data protocol.RoomUpdateData, stools int) {
	created := protocol.RoomCreatedData{
		RoomID:  r.ID,
		Players: data.Players,
		Stools:  stools,
		Current: data.Current,
		Target:  data.Target,
	}
	raw, _ := json.Marshal(created)
	env := protocol.Envelope{Cmd: ccmd.RoomCreated, Data: raw, Code: 0, Msg: "ok"}
	r.push.ToPlayer(joinerID, env)
	r.broadcast(ccmd.RoomUpdate, data)
}

func (r *Room) sendLobbyPush(created bool, data protocol.RoomUpdateData, stools int) {
	if created {
		r.broadcast(ccmd.RoomCreated, protocol.RoomCreatedData{
			RoomID:  r.ID,
			Players: data.Players,
			Stools:  stools,
			Current: data.Current,
			Target:  data.Target,
		})
	}
	r.broadcast(ccmd.RoomUpdate, data)
}

func (r *Room) AddBots(bots []protocol.PlayerInfo) error {
	r.mu.Lock()
	if r.phase != PhaseLobby {
		r.mu.Unlock()
		return fmt.Errorf("not in lobby")
	}
	for _, b := range bots {
		if len(r.players) >= r.Cfg.RoomSize {
			break
		}
		r.players[b.PlayerID] = &Player{Info: b, Alive: true}
		r.order = append(r.order, b.PlayerID)
	}
	data := r.roomUpdateDataLocked()
	stools := r.stoolCountLocked()
	shouldStart := len(r.players) >= r.Cfg.RoomSize
	immediate := false
	if shouldStart {
		immediate = r.allRealPlayersFullLocked()
		r.phase = PhaseCountdown
	}
	r.mu.Unlock()

	r.sendLobbyPush(false, data, stools)
	if shouldStart {
		r.beginRound(immediate)
	}
	return nil
}

func (r *Room) Leave(playerID string) (destroyed bool) {
	r.mu.Lock()
	p, ok := r.players[playerID]
	if !ok || !p.Alive {
		r.mu.Unlock()
		return false
	}
	r.removePlayerLocked(playerID)
	switch r.phase {
	case PhaseLobby:
		humans := r.realHumanCountLocked()
		if len(r.players) == 0 || humans == 0 {
			r.mu.Unlock()
			return true
		}
		data := r.roomUpdateDataLocked()
		r.mu.Unlock()
		r.broadcast(ccmd.RoomUpdate, data)
		return false
	case PhaseCountdown, PhaseGrabbing, PhaseSettle:
		data := r.roomUpdateDataLocked()
		humans := r.realHumanCountLocked()
		r.mu.Unlock()
		if humans == 0 {
			return true
		}
		r.broadcast(ccmd.RoomUpdate, data)
		return false
	default:
		r.mu.Unlock()
		return false
	}
}

func (r *Room) removePlayerLocked(playerID string) {
	delete(r.players, playerID)
	for i, id := range r.order {
		if id == playerID {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}

func (r *Room) tryStartIfFull() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tryStartIfFullLocked()
}

func (r *Room) tryStartIfFullLocked() {
	if r.phase != PhaseLobby {
		return
	}
	if len(r.players) < r.Cfg.RoomSize {
		return
	}
	immediate := r.allRealPlayersFullLocked()
	r.phase = PhaseCountdown
	r.beginRoundLocked(immediate)
}

func (r *Room) allRealPlayersFullLocked() bool {
	n := 0
	for _, p := range r.players {
		if p.Alive && !p.Info.IsBot {
			n++
		}
	}
	return n >= r.Cfg.RoomSize
}

func (r *Room) realHumanCountLocked() int {
	n := 0
	for _, p := range r.players {
		if p.Alive && !p.Info.IsBot {
			n++
		}
	}
	return n
}

func (r *Room) playerInfos() []protocol.PlayerInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]protocol.PlayerInfo, 0, len(r.order))
	for _, id := range r.order {
		if p, ok := r.players[id]; ok && p.Alive {
			out = append(out, p.Info)
		}
	}
	return out
}

func (r *Room) stoolCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stoolCountLocked()
}

func (r *Room) roomUpdateData() protocol.RoomUpdateData {
	return r.roomUpdateDataLocked()
}

func (r *Room) roomUpdateDataLocked() protocol.RoomUpdateData {
	players := make([]protocol.PlayerInfo, 0, len(r.order))
	for _, id := range r.order {
		if p, ok := r.players[id]; ok && p.Alive {
			players = append(players, p.Info)
		}
	}
	return protocol.RoomUpdateData{
		RoomID:  r.ID,
		Players: players,
		Current: len(players),
		Target:  r.Cfg.RoomSize,
	}
}

func (r *Room) stoolCountLocked() int {
	n := 0
	for _, id := range r.order {
		if p, ok := r.players[id]; ok && p.Alive {
			n++
		}
	}
	if n > 0 {
		return n - 1
	}
	return 0
}

func (r *Room) LobbySnapshot() protocol.RoomUpdateData {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.roomUpdateDataLocked()
}

func (r *Room) pushLobbyState(created bool) {
	r.mu.Lock()
	data := r.roomUpdateDataLocked()
	stools := r.stoolCountLocked()
	r.mu.Unlock()
	r.sendLobbyPush(created, data, stools)
}

func (r *Room) beginRound(immediate bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.beginRoundLocked(immediate)
}

func (r *Room) beginRoundLocked(immediate bool) {
	if immediate {
		select {
		case <-r.done:
		case r.inbox <- event{typ: evStartGrab}:
		default:
		}
		return
	}
	sec := r.Cfg.RoundCountdownSec
	round := r.round
	go func() {
		for i := sec; i >= 1; i-- {
			select {
			case <-r.done:
				return
			default:
			}
			r.broadcast(ccmd.Countdown, protocol.CountdownData{RoomID: r.ID, Seconds: i, Round: round})
			time.Sleep(time.Second)
		}
		select {
		case <-r.done:
		case r.inbox <- event{typ: evStartGrab}:
		}
	}()
}

func (r *Room) scheduleCountdown() {
	r.beginRound(false)
}

func (r *Room) loop() {
	for {
		select {
		case <-r.done:
			return
		case ev := <-r.inbox:
			switch ev.typ {
			case evStartGrab:
				r.startGrabbing()
			case evTickGrabWindow:
				if r.phase == PhaseGrabbing {
					r.settle()
				}
			case evGrab, evBotGrab:
				stoolID := ev.stoolID
				if ev.typ == evGrab && stoolID == "" {
					stoolID = r.randomEmptyStool()
					if stoolID == "" {
						res := grabResult{false, "stool_taken"}
						if ev.reply != nil {
							ev.reply <- res
						}
						continue
					}
				}
				res := r.tryOccupy(ev.playerID, stoolID)
				if ev.reply != nil {
					ev.reply <- res
				}
			case evSettle:
				if r.phase == PhaseGrabbing {
					r.settle()
				}
			}
		}
	}
}

func (r *Room) startGrabbing() {
	r.mu.Lock()
	r.phase = PhaseGrabbing
	r.stools = make(map[string]string)
	alive := r.aliveInfosLocked()
	n := len(alive) - 1
	if n < 1 {
		r.mu.Unlock()
		if len(alive) == 1 {
			r.finish(alive[0])
		}
		return
	}
	stoolIDs := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("s%d", i+1)
		r.stools[id] = ""
		stoolIDs = append(stoolIDs, id)
	}
	for _, p := range r.players {
		p.Seated = ""
	}
	round := r.round
	bots := make([]string, 0)
	for _, p := range r.players {
		if p.Alive && p.Info.IsBot {
			bots = append(bots, p.Info.PlayerID)
		}
	}
	base := r.Cfg.BotGrabDelayMs
	stoolCount := n
	r.mu.Unlock()

	r.broadcast(ccmd.RoundStart, protocol.RoundStartData{
		RoomID: r.ID, Round: round, Stools: stoolIDs, Players: alive,
	})
	go func() {
		time.Sleep(time.Duration(r.Cfg.GrabWindowSec) * time.Second)
		select {
		case <-r.done:
		case r.inbox <- event{typ: evTickGrabWindow}:
		}
	}()
	minBotDelay := base * 2
	if stoolCount == 1 {
		// 最后一轮仅 1 把凳子：机器人至少等半个抢凳窗口再出手
		halfWindow := r.Cfg.GrabWindowSec * 1000 / 2
		if halfWindow > minBotDelay {
			minBotDelay = halfWindow
		}
	}
	for i, pid := range bots {
		idx := i
		delay := minBotDelay + idx*1000 + rand.Intn(base)
		go func(playerID string, d int) {
			time.Sleep(time.Duration(d) * time.Millisecond)
			stool := r.randomEmptyStool()
			if stool == "" {
				return
			}
			select {
			case <-r.done:
			case r.inbox <- event{typ: evBotGrab, playerID: playerID, stoolID: stool}:
			}
		}(pid, delay)
	}
}

func (r *Room) randomEmptyStool() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var empty []string
	for id, occ := range r.stools {
		if occ == "" {
			empty = append(empty, id)
		}
	}
	if len(empty) == 0 {
		return ""
	}
	return empty[rand.Intn(len(empty))]
}

func (r *Room) Grab(playerID, stoolID string) (bool, string) {
	ch := make(chan grabResult, 1)
	select {
	case <-r.done:
		return false, "room_closed"
	case r.inbox <- event{typ: evGrab, playerID: playerID, stoolID: stoolID, reply: ch}:
	case <-time.After(2 * time.Second):
		return false, "busy"
	}
	select {
	case res := <-ch:
		return res.ok, res.reason
	case <-time.After(2 * time.Second):
		return false, "timeout"
	}
}

func (r *Room) tryOccupy(playerID, stoolID string) grabResult {
	r.mu.Lock()
	if r.phase != PhaseGrabbing {
		r.mu.Unlock()
		return grabResult{false, "not_grabbing"}
	}
	p, ok := r.players[playerID]
	if !ok || !p.Alive {
		r.mu.Unlock()
		return grabResult{false, "not_alive"}
	}
	if p.Seated != "" {
		r.mu.Unlock()
		return grabResult{false, "already_seated"}
	}
	occ, exists := r.stools[stoolID]
	if !exists {
		r.mu.Unlock()
		return grabResult{false, "invalid_stool"}
	}
	if occ != "" {
		r.mu.Unlock()
		return grabResult{false, "stool_taken"}
	}
	r.stools[stoolID] = playerID
	p.Seated = stoolID
	nickname := p.Info.Nickname
	isBot := p.Info.IsBot
	r.mu.Unlock()
	if !isBot && r.mgr != nil && r.mgr.redis != nil {
		_ = rank.IncrGrab(r.mgr.redis, playerID)
	}
	r.broadcast(ccmd.StoolTaken, protocol.StoolTakenData{
		RoomID: r.ID, StoolID: stoolID, PlayerID: playerID, Nickname: nickname,
	})
	// 不在凳子抢完时立即结算，等抢凳窗口结束，给真人留出操作时间。
	return grabResult{true, ""}
}

func (r *Room) settle() {
	r.mu.Lock()
	r.phase = PhaseSettle
	var survivors, eliminated []protocol.PlayerInfo
	for _, id := range r.order {
		p := r.players[id]
		if !p.Alive {
			continue
		}
		if p.Seated == "" {
			p.Alive = false
			eliminated = append(eliminated, p.Info)
		} else {
			survivors = append(survivors, p.Info)
		}
	}
	round := r.round
	r.mu.Unlock()

	r.broadcast(ccmd.RoundResult, protocol.RoundResultData{
		RoomID: r.ID, Round: round, Survivors: survivors, Eliminated: eliminated,
	})
	if len(survivors) <= 1 {
		if len(survivors) == 1 {
			r.finish(survivors[0])
		} else {
			r.finish(protocol.PlayerInfo{Nickname: "无"})
		}
		return
	}
	r.mu.Lock()
	r.round++
	r.phase = PhaseCountdown
	r.mu.Unlock()
	time.AfterFunc(1500*time.Millisecond, func() {
		select {
		case <-r.done:
		default:
			r.scheduleCountdown()
		}
	})
}

func (r *Room) finish(winner protocol.PlayerInfo) {
	r.mu.Lock()
	r.phase = PhaseFinished
	r.mu.Unlock()
	if !winner.IsBot && winner.PlayerID != "" && r.mgr != nil && r.mgr.redis != nil {
		_ = rank.IncrWin(r.mgr.redis, winner.PlayerID)
	}
	r.broadcast(ccmd.GameOver, protocol.GameOverData{RoomID: r.ID, Winner: winner})
	roomID := r.ID
	realIDs := r.RealPlayerIDs()
	mgr := r.mgr
	time.AfterFunc(2*time.Second, func() {
		if mgr != nil {
			mgr.finishRoom(roomID, realIDs)
		} else {
			r.close()
		}
	})
}

func (r *Room) aliveInfosLocked() []protocol.PlayerInfo {
	out := make([]protocol.PlayerInfo, 0)
	for _, id := range r.order {
		p := r.players[id]
		if p.Alive {
			out = append(out, p.Info)
		}
	}
	return out
}

func (r *Room) RealPlayerIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, id := range r.order {
		p := r.players[id]
		if !p.Info.IsBot {
			ids = append(ids, id)
		}
	}
	return ids
}

func (r *Room) broadcast(cmd int32, data any) {
	raw, _ := json.Marshal(data)
	env := protocol.Envelope{Cmd: cmd, Seq: 0, Code: 0, Msg: "ok", Data: raw}
	r.push.ToPlayers(r.RealPlayerIDs(), env)
}

func (r *Room) broadcastLocked(cmd int32, data any) {
	raw, _ := json.Marshal(data)
	env := protocol.Envelope{Cmd: cmd, Seq: 0, Code: 0, Msg: "ok", Data: raw}
	ids := make([]string, 0)
	for _, id := range r.order {
		p := r.players[id]
		if !p.Info.IsBot {
			ids = append(ids, id)
		}
	}
	r.push.ToPlayers(ids, env)
}
