package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type PauseLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPauseLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PauseLogic {
	return &PauseLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *PauseLogic) Pause(in *promotion.Action) (*promotion.Result, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, true); err != nil {
		return nil, err
	}
	if in.Id < 1 {
		return nil, invalid("无效的活动 ID")
	}
	return result(l.svcCtx.Store.Pause(l.ctx, in.Id))
}
