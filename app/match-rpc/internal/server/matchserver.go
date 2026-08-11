package server

import (
	"context"

	"musical-chairs/app/match-rpc/internal/cmd"
	"musical-chairs/rpc/pb"
)

type MatchServer struct {
	pb.UnimplementedMatchServer
	dispatcher *cmd.Dispatcher
}

func NewMatchServer(d *cmd.Dispatcher) *MatchServer {
	return &MatchServer{dispatcher: d}
}

func (s *MatchServer) Dispatch(ctx context.Context, in *pb.DispatchReq) (*pb.DispatchResp, error) {
	rspCmd, body, code, msg := s.dispatcher.Handle(ctx, in.Cmd, in.Body, in.PlayerId)
	return &pb.DispatchResp{Cmd: rspCmd, Body: body, Code: code, Msg: msg}, nil
}

func (s *MatchServer) DispatchJSON(ctx context.Context, in *pb.DispatchJSONReq) (*pb.DispatchJSONResp, error) {
	rspCmd, data, code, msg := s.dispatcher.Handle(ctx, in.Cmd, in.DataJson, in.PlayerId)
	return &pb.DispatchJSONResp{Cmd: rspCmd, Seq: in.Seq, Code: code, Msg: msg, DataJson: data}, nil
}
