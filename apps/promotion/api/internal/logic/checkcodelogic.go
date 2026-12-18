// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CheckCodeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCheckCodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckCodeLogic {
	return &CheckCodeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CheckCodeLogic) CheckCode(req *types.ExchangeReq) (resp *types.Result, err error) {
	return redeem(l.ctx, l.svcCtx, req.Code, true)
}
