package cmd

// Command constants mirror common/proto/cmd.proto for JSON clients.
const (
	LoginReq       int32 = 20001
	LoginRsp       int32 = 20002
	CreateCharReq  int32 = 20003
	CreateCharRsp  int32 = 20004
	GetCharReq     int32 = 20005
	GetCharRsp     int32 = 20006

	StartMatchReq  int32 = 20101
	StartMatchRsp  int32 = 20102
	CancelMatchReq int32 = 20103
	CancelMatchRsp int32 = 20104
	MatchUpdate    int32 = 20106

	CreateRoomReq int32 = 20201
	CreateRoomRsp int32 = 20202
	RoomCreated   int32 = 20204
	Countdown     int32 = 20206
	RoundStart    int32 = 20208
	GrabStoolReq  int32 = 20209
	GrabStoolRsp  int32 = 20210
	StoolTaken    int32 = 20212
	RoundResult   int32 = 20214
	GameOver      int32 = 20216
	AuthOK        int32 = 20218
	LeaveRoomReq  int32 = 20220
	LeaveRoomRsp  int32 = 20221
	RoomUpdate    int32 = 20222

	// gateway / connection 20901-20999（网关本地处理，不转发 RPC）
	HeartbeatReq int32 = 20901
	HeartbeatRsp int32 = 20902
)

func ServiceFor(c int32) string {
	switch {
	case c >= 20001 && c <= 20099:
		return "user"
	case c >= 20101 && c <= 20199:
		return "match"
	case c >= 20201 && c <= 20299:
		return "game"
	case c >= 20901 && c <= 20999:
		return "gateway"
	default:
		return ""
	}
}
