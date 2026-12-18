package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeleteDraftLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteDraftLogic {
	return &DeleteDraftLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeleteDraftLogic) DeleteDraft(in *promotion.Action) (*promotion.Result, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, true); err != nil {
		return nil, err
	}
	if in.Id < 1 {
		return nil, invalid("无效的活动 ID")
	}
	return result(l.svcCtx.Store.DeleteDraft(l.ctx, in.Id))
}
