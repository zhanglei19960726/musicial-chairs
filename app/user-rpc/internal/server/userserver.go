package server

import (
	"context"

	"musical-chairs/rpc/pb"
	"musical-chairs/app/user-rpc/internal/cmd"
	"musical-chairs/app/user-rpc/internal/svc"
)

type UserServer struct {
	pb.UnimplementedUserServer
	dispatcher *cmd.Dispatcher
}

func NewUserServer(svcCtx *svc.ServiceContext, d *cmd.Dispatcher) *UserServer {
	return &UserServer{dispatcher: d}
}

func (s *UserServer) Dispatch(ctx context.Context, in *pb.DispatchReq) (*pb.DispatchResp, error) {
	rspCmd, body, code, msg := s.dispatcher.Handle(ctx, in.Cmd, 0, in.Body, in.PlayerId)
	return &pb.DispatchResp{Cmd: rspCmd, Body: body, Code: code, Msg: msg}, nil
}

func (s *UserServer) DispatchJSON(ctx context.Context, in *pb.DispatchJSONReq) (*pb.DispatchJSONResp, error) {
	rspCmd, data, code, msg := s.dispatcher.Handle(ctx, in.Cmd, in.Seq, in.DataJson, in.PlayerId)
	return &pb.DispatchJSONResp{Cmd: rspCmd, Seq: in.Seq, Code: code, Msg: msg, DataJson: data}, nil
}
