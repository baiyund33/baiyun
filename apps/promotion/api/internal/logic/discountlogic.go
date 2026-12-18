// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type DiscountLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDiscountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DiscountLogic {
	return &DiscountLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DiscountLogic) Discount(req *types.QuoteReq) (resp *types.QuoteResp, err error) {
	return preview(l.ctx, l.svcCtx, req, true)
}
