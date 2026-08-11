package server

import (
	"context"

	"musical-chairs/app/game-rpc/internal/cmd"
	"musical-chairs/rpc/pb"
)

type GameServer struct {
	pb.UnimplementedGameServer
	dispatcher *cmd.Dispatcher
}

func NewGameServer(d *cmd.Dispatcher) *GameServer {
	return &GameServer{dispatcher: d}
}

func (s *GameServer) Dispatch(ctx context.Context, in *pb.DispatchReq) (*pb.DispatchResp, error) {
	rspCmd, body, code, msg := s.dispatcher.Handle(ctx, in.Cmd, in.Body, in.PlayerId)
	return &pb.DispatchResp{Cmd: rspCmd, Body: body, Code: code, Msg: msg}, nil
}

func (s *GameServer) DispatchJSON(ctx context.Context, in *pb.DispatchJSONReq) (*pb.DispatchJSONResp, error) {
	rspCmd, data, code, msg := s.dispatcher.Handle(ctx, in.Cmd, in.DataJson, in.PlayerId)
	return &pb.DispatchJSONResp{Cmd: rspCmd, Seq: in.Seq, Code: code, Msg: msg, DataJson: data}, nil
}
