package logic

import (
	"context"

	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"

	"github.com/zeromicro/go-zero/core/logx"
)

type NoticesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewNoticesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *NoticesLogic {
	return &NoticesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *NoticesLogic) Notices(in *trade.Query) (*trade.NoticePage, error) {
	if e := auth(l.ctx, l.svcCtx, in.ActorId); e != nil {
		return nil, e
	}
	if !valid(in) {
		return nil, invalid()
	}
	return result(l.svcCtx.Store.Notices(l.ctx, in))
}
