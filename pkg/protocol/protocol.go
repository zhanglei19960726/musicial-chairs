package protocol

import "encoding/json"

// Envelope is the unified JSON packet for HTTP / WS / gateway.
type Envelope struct {
	Cmd  int32           `json:"cmd"`
	Seq  int64           `json:"seq"`
	Code int32           `json:"code,omitempty"`
	Msg  string          `json:"msg,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type LoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginRsp struct {
	Token         string `json:"token"`
	PlayerID      string `json:"player_id"`
	HasCharacter  bool   `json:"has_character"`
	Nickname      string `json:"nickname,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
}

type CreateCharReq struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type Character struct {
	PlayerID string `json:"player_id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	IsBot    bool   `json:"is_bot,omitempty"`
}

type StartMatchReq struct{}

type CancelMatchReq struct{}

type MatchUpdateData struct {
	Current   int  `json:"current"`
	Target    int  `json:"target"`
	FilledBot bool `json:"filled_bot,omitempty"`
}

type PlayerInfo struct {
	PlayerID string `json:"player_id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	IsBot    bool   `json:"is_bot"`
}

type CreateRoomReq struct {
	Players []PlayerInfo `json:"players"`
	Config  RoomConfig   `json:"config"`
	Action  string       `json:"action,omitempty"` // lobby, join, fill_bots, state
	RoomID  string       `json:"room_id,omitempty"`
}

type RoomConfig struct {
	RoomSize           int `json:"room_size"`
	RoundCountdownSec  int `json:"round_countdown_sec"`
	GrabWindowSec      int `json:"grab_window_sec"`
	BotGrabDelayMs     int `json:"bot_grab_delay_ms"`
}

type RoomCreatedData struct {
	RoomID  string       `json:"room_id"`
	Players []PlayerInfo `json:"players"`
	Stools  int          `json:"stools"`
	Current int          `json:"current,omitempty"`
	Target  int          `json:"target,omitempty"`
}

type CountdownData struct {
	RoomID  string `json:"room_id"`
	Seconds int    `json:"seconds"`
	Round   int    `json:"round"`
}

type RoundStartData struct {
	RoomID  string       `json:"room_id"`
	Round   int          `json:"round"`
	Stools  []string     `json:"stools"`
	Players []PlayerInfo `json:"players"`
}

type GrabStoolReq struct {
	RoomID  string `json:"room_id"`
	StoolID string `json:"stool_id"`
}

type GrabStoolRsp struct {
	OK      bool   `json:"ok"`
	StoolID string `json:"stool_id,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type StoolTakenData struct {
	RoomID   string `json:"room_id"`
	StoolID  string `json:"stool_id"`
	PlayerID string `json:"player_id"`
	Nickname string `json:"nickname"`
}

type RoundResultData struct {
	RoomID     string       `json:"room_id"`
	Round      int          `json:"round"`
	Survivors  []PlayerInfo `json:"survivors"`
	Eliminated []PlayerInfo `json:"eliminated"`
}

type GameOverData struct {
	RoomID  string     `json:"room_id"`
	Winner  PlayerInfo `json:"winner"`
}

type LeaveRoomReq struct {
	RoomID string `json:"room_id"`
}

type RoomUpdateData struct {
	RoomID  string       `json:"room_id"`
	Players []PlayerInfo `json:"players"`
	Current int          `json:"current"`
	Target  int          `json:"target"`
}

type AuthOKData struct {
	PlayerID string `json:"player_id"`
}
