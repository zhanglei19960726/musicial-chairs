package logic

import (
	"context"
	"encoding/json"

	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type LoginLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLoginLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginLogic {
	return &LoginLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *LoginLogic) Login(req *types.LoginReq) (*types.ApiResp, error) {
	raw, _ := json.Marshal(req)
	rsp, err := l.svcCtx.Clients.User.DispatchJSON(l.ctx, &pb.DispatchJSONReq{
		Cmd: pb.CMD_LOGIN_REQ, DataJson: raw,
	})
	if err != nil {
		return &types.ApiResp{Code: 500, Msg: err.Error()}, nil
	}
	var data any
	_ = json.Unmarshal(rsp.DataJson, &data)
	return &types.ApiResp{Cmd: int32(rsp.Cmd), Code: rsp.Code, Msg: rsp.Msg, Data: data}, nil
}
