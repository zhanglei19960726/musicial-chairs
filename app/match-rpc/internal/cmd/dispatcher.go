package cmd

import (
	"context"
	"encoding/json"

	"musical-chairs/app/match-rpc/internal/logic"
	"musical-chairs/rpc/pb"
)

type Dispatcher struct {
	logic *logic.MatchLogic
}

func NewDispatcher(l *logic.MatchLogic) *Dispatcher {
	return &Dispatcher{logic: l}
}

func (d *Dispatcher) Handle(_ context.Context, cmd pb.CMD, _ json.RawMessage, playerID string) (pb.CMD, []byte, int32, string) {
	switch cmd {
	case pb.CMD_START_MATCH_REQ:
		if err := d.logic.StartMatch(playerID); err != nil {
			return pb.CMD_START_MATCH_RSP, nil, 400, err.Error()
		}
		return pb.CMD_START_MATCH_RSP, []byte(`{}`), 0, "ok"
	case pb.CMD_CANCEL_MATCH_REQ:
		if err := d.logic.CancelMatch(playerID); err != nil {
			return pb.CMD_CANCEL_MATCH_RSP, nil, 400, err.Error()
		}
		return pb.CMD_CANCEL_MATCH_RSP, []byte(`{}`), 0, "ok"
	default:
		return cmd, nil, 404, "unknown cmd"
	}
}
