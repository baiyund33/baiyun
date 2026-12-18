// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type AvailableLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAvailableLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AvailableLogic {
	return &AvailableLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AvailableLogic) Available(req *types.QuoteReq) (resp *types.QuoteResp, err error) {
	return preview(l.ctx, l.svcCtx, req, false)
}
