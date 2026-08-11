package cmd

import (
	"context"
	"encoding/json"

	"musical-chairs/pkg/protocol"
	"musical-chairs/app/game-rpc/internal/logic"
	"musical-chairs/rpc/pb"
)

type Dispatcher struct {
	logic *logic.GameLogic
}

func NewDispatcher(l *logic.GameLogic) *Dispatcher {
	return &Dispatcher{logic: l}
}

func (d *Dispatcher) Handle(_ context.Context, cmd pb.CMD, data json.RawMessage, playerID string) (pb.CMD, []byte, int32, string) {
	switch cmd {
	case pb.CMD_CREATE_ROOM_REQ:
		var req protocol.CreateRoomReq
		if err := json.Unmarshal(data, &req); err != nil {
			return pb.CMD_CREATE_ROOM_RSP, nil, 400, "bad request"
		}
		out, err := d.logic.DispatchRoom(req)
		if err != nil {
			return pb.CMD_CREATE_ROOM_RSP, nil, 400, err.Error()
		}
		raw, _ := json.Marshal(out)
		return pb.CMD_CREATE_ROOM_RSP, raw, 0, "ok"
	case pb.CMD_LEAVE_ROOM_REQ:
		var req protocol.LeaveRoomReq
		if err := json.Unmarshal(data, &req); err != nil {
			return pb.CMD_LEAVE_ROOM_RSP, nil, 400, "bad request"
		}
		if err := d.logic.LeaveRoom(playerID, req); err != nil {
			return pb.CMD_LEAVE_ROOM_RSP, nil, 400, err.Error()
		}
		return pb.CMD_LEAVE_ROOM_RSP, []byte(`{}`), 0, "ok"
	case pb.CMD_GRAB_STOOL_REQ:
		var req protocol.GrabStoolReq
		if err := json.Unmarshal(data, &req); err != nil {
			return pb.CMD_GRAB_STOOL_RSP, nil, 400, "bad request"
		}
		out, err := d.logic.GrabStool(playerID, req)
		if err != nil {
			return pb.CMD_GRAB_STOOL_RSP, nil, 500, err.Error()
		}
		raw, _ := json.Marshal(out)
		code := int32(0)
		msg := "ok"
		if !out.OK {
			code = 409
			msg = out.Reason
		}
		return pb.CMD_GRAB_STOOL_RSP, raw, code, msg
	default:
		return cmd, nil, 404, "unknown cmd"
	}
}
