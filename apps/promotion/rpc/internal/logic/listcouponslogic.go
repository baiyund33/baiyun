package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListCouponsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCouponsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCouponsLogic {
	return &ListCouponsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListCouponsLogic) ListCoupons(in *promotion.PageRequest) (*promotion.CouponPage, error) {
	if !validPage(in) || (in.View != "center" && in.View != "admin" && in.View != "wallet") {
		return nil, invalid("分页或视图无效")
	}
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, in.View == "admin"); err != nil {
		return nil, err
	}
	out, err := l.svcCtx.Store.Page(l.ctx, in)
	if err != nil {
		return nil, dbErr(err)
	}
	out.Admin = l.svcCtx.Admins[in.ActorId]
	return out, nil
}
