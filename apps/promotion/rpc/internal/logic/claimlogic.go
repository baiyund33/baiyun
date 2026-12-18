package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ClaimLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewClaimLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ClaimLogic {
	return &ClaimLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ClaimLogic) Claim(in *promotion.ClaimRequest) (*promotion.Result, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, false); err != nil {
		return nil, err
	}
	if in.CouponId < 1 || in.Serial < 0 || (in.CheckOnly && in.Serial == 0) {
		return nil, invalid("领取参数有误")
	}
	return result(l.svcCtx.Store.Claim(l.ctx, in))
}
