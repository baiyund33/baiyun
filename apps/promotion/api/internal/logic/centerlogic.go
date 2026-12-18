// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CenterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCenterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CenterLogic {
	return &CenterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CenterLogic) Center(req *types.PageReq) (resp *types.CouponPage, err error) {
	return page(l.ctx, l.svcCtx, req, "center")
}
