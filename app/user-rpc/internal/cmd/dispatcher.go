package cmd

import (
	"context"
	"encoding/json"

	"musical-chairs/pkg/protocol"
	"musical-chairs/rpc/pb"
	"musical-chairs/app/user-rpc/internal/logic"
)

type Dispatcher struct {
	logic *logic.UserLogic
}

func NewDispatcher(l *logic.UserLogic) *Dispatcher {
	return &Dispatcher{logic: l}
}

func (d *Dispatcher) Handle(_ context.Context, cmd pb.CMD, _ int64, data json.RawMessage, playerID string) (pb.CMD, []byte, int32, string) {
	switch cmd {
	case pb.CMD_LOGIN_REQ:
		var req protocol.LoginReq
		if err := json.Unmarshal(data, &req); err != nil {
			return pb.CMD_LOGIN_RSP, nil, 400, "bad request"
		}
		out, err := d.logic.Login(req)
		if err != nil {
			return pb.CMD_LOGIN_RSP, nil, 401, err.Error()
		}
		raw, _ := json.Marshal(out)
		return pb.CMD_LOGIN_RSP, raw, 0, "ok"
	case pb.CMD_CREATE_CHAR_REQ:
		var req protocol.CreateCharReq
		if err := json.Unmarshal(data, &req); err != nil {
			return pb.CMD_CREATE_CHAR_RSP, nil, 400, "bad request"
		}
		out, err := d.logic.CreateCharacter(playerID, req)
		if err != nil {
			return pb.CMD_CREATE_CHAR_RSP, nil, 400, err.Error()
		}
		raw, _ := json.Marshal(out)
		return pb.CMD_CREATE_CHAR_RSP, raw, 0, "ok"
	case pb.CMD_GET_CHAR_REQ:
		out, err := d.logic.GetCharacter(playerID)
		if err != nil {
			return pb.CMD_GET_CHAR_RSP, nil, 500, err.Error()
		}
		if out == nil {
			return pb.CMD_GET_CHAR_RSP, nil, 404, "no character"
		}
		raw, _ := json.Marshal(out)
		return pb.CMD_GET_CHAR_RSP, raw, 0, "ok"
	default:
		return cmd, nil, 404, "unknown cmd"
	}
}
