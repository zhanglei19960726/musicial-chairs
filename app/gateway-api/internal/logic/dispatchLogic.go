package logic

import (
	"context"
	"encoding/json"
	"strings"

	ccmd "musical-chairs/pkg/cmd"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type DispatchLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	token  string
}

func NewDispatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DispatchLogic {
	return &DispatchLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *DispatchLogic) WithToken(authHeader string) *DispatchLogic {
	l.token = strings.TrimPrefix(authHeader, "Bearer ")
	return l
}

func (l *DispatchLogic) Dispatch(env *protocol.Envelope) (*types.ApiResp, error) {
	pid := ""
	if l.token != "" {
		pid, _ = redisstore.GetTokenPlayerID(l.svcCtx.Redis, l.token)
	}
	svcName := ""
	for _, route := range l.svcCtx.Config.CmdRoutes {
		if env.Cmd >= route.Min && env.Cmd <= route.Max {
			svcName = route.Service
			break
		}
	}
	if svcName == "" {
		svcName = ccmd.ServiceFor(env.Cmd)
	}
	rsp, err := l.svcCtx.Clients.Dispatch(l.ctx, svcName, &pb.DispatchJSONReq{
		Cmd: pb.CMD(env.Cmd), Seq: env.Seq, DataJson: env.Data, PlayerId: pid,
	})
	if err != nil {
		return &types.ApiResp{Code: 500, Msg: err.Error()}, nil
	}
	var data any
	_ = json.Unmarshal(rsp.DataJson, &data)
	return &types.ApiResp{
		Cmd: int32(rsp.Cmd), Seq: rsp.Seq, Code: rsp.Code, Msg: rsp.Msg, Data: data,
	}, nil
}
