package logic

import (
	"context"

	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"

	"github.com/zeromicro/go-zero/core/logx"
)

type ChangeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewChangeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeLogic {
	return &ChangeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ChangeLogic) Change(in *trade.ChangeRequest) (*trade.Order, error) {
	if e := auth(l.ctx, l.svcCtx, in.ActorId); e != nil {
		return nil, e
	}
	if in.Id <= 0 {
		return nil, invalid()
	}
	return result(l.svcCtx.Store.Change(l.ctx, in))
}
