package logic

import (
	"context"
	"encoding/json"
	"strings"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type LogoutLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	token  string
}

func NewLogoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LogoutLogic {
	return &LogoutLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *LogoutLogic) WithToken(authHeader string) *LogoutLogic {
	l.token = strings.TrimPrefix(authHeader, "Bearer ")
	return l
}

func (l *LogoutLogic) Logout() (*types.ApiResp, error) {
	if l.token == "" {
		return &types.ApiResp{Code: 401, Msg: "unauthorized"}, nil
	}
	pid, err := redisstore.GetTokenPlayerID(l.svcCtx.Redis, l.token)
	if err != nil || pid == "" {
		return &types.ApiResp{Code: 401, Msg: "invalid token"}, nil
	}

	_, _ = l.svcCtx.Clients.Match.DispatchJSON(l.ctx, &pb.DispatchJSONReq{
		Cmd: pb.CMD_CANCEL_MATCH_REQ, PlayerId: pid,
	})

	if roomID, _ := redisstore.GetPlayerRoom(l.svcCtx.Redis, pid); roomID != "" {
		raw, _ := json.Marshal(protocol.LeaveRoomReq{RoomID: roomID})
		_, _ = l.svcCtx.Clients.Dispatch(l.ctx, "game", &pb.DispatchJSONReq{
			Cmd: pb.CMD_LEAVE_ROOM_REQ, DataJson: raw, PlayerId: pid,
		})
	}

	_ = redisstore.DelToken(l.svcCtx.Redis, l.token)
	_ = redisstore.DelPlayerGW(l.svcCtx.Redis, pid)

	return &types.ApiResp{Code: 0, Msg: "ok", Data: map[string]any{}}, nil
}
