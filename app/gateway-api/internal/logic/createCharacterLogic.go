package logic

import (
	"context"
	"encoding/json"
	"strings"

	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateCharacterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	token  string
}

func NewCreateCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateCharacterLogic {
	return &CreateCharacterLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *CreateCharacterLogic) WithToken(authHeader string) *CreateCharacterLogic {
	l.token = strings.TrimPrefix(authHeader, "Bearer ")
	return l
}

func (l *CreateCharacterLogic) CreateCharacter(req *types.CreateCharReq) (*types.ApiResp, error) {
	if l.token == "" {
		return &types.ApiResp{Code: 401, Msg: "unauthorized"}, nil
	}
	pid, err := redisstore.GetTokenPlayerID(l.svcCtx.Redis, l.token)
	if err != nil || pid == "" {
		return &types.ApiResp{Code: 401, Msg: "invalid token"}, nil
	}
	raw, _ := json.Marshal(req)
	rsp, err := l.svcCtx.Clients.User.DispatchJSON(l.ctx, &pb.DispatchJSONReq{
		Cmd: pb.CMD_CREATE_CHAR_REQ, DataJson: raw, PlayerId: pid,
	})
	if err != nil {
		return &types.ApiResp{Code: 500, Msg: err.Error()}, nil
	}
	var data any
	_ = json.Unmarshal(rsp.DataJson, &data)
	return &types.ApiResp{Cmd: int32(rsp.Cmd), Code: rsp.Code, Msg: rsp.Msg, Data: data}, nil
}
