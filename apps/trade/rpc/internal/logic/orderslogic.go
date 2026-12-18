package logic

import (
	"context"

	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"

	"github.com/zeromicro/go-zero/core/logx"
)

type OrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OrdersLogic {
	return &OrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *OrdersLogic) Orders(in *trade.Query) (*trade.OrderPage, error) {
	if e := auth(l.ctx, l.svcCtx, in.ActorId); e != nil {
		return nil, e
	}
	if !valid(in) {
		return nil, invalid()
	}
	return result(l.svcCtx.Store.Orders(l.ctx, in))
}
