package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListCodesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCodesLogic {
	return &ListCodesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListCodesLogic) ListCodes(in *promotion.PageRequest) (*promotion.CodePage, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, true); err != nil {
		return nil, err
	}
	if !validPage(in) || in.CouponId <= 0 {
		return nil, invalid("批次或分页无效")
	}
	out, err := l.svcCtx.Store.Codes(l.ctx, in)
	if err != nil {
		return nil, dbErr(err)
	}
	return out, nil
}
