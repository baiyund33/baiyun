package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type SaveDraftLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSaveDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveDraftLogic {
	return &SaveDraftLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SaveDraftLogic) SaveDraft(in *promotion.DraftRequest) (*promotion.Result, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, true); err != nil {
		return nil, err
	}
	if err := validate(in.Coupon); err != nil {
		return nil, err
	}
	return result(l.svcCtx.Store.Save(l.ctx, in.Coupon, in.ActorId))
}
