package logic

import (
	"context"
	"strconv"

	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/pkg/rank"

	"github.com/zeromicro/go-zero/core/logx"
)

type LeaderboardLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLeaderboardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LeaderboardLogic {
	return &LeaderboardLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *LeaderboardLogic) Get(typ string, limit int, viewerID string) (*rank.Board, error) {
	return rank.GetBoard(l.svcCtx.Redis, typ, limit, viewerID)
}

func ParseLeaderboardLimit(raw string) int {
	if raw == "" {
		return 10
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 10
	}
	return n
}
