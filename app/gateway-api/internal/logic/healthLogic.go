package logic

import (
	"context"

	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type HealthLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewHealthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HealthLogic {
	return &HealthLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *HealthLogic) Health() (*types.ApiResp, error) {
	return &types.ApiResp{Code: 0, Msg: "ok", Data: "ok"}, nil
}
