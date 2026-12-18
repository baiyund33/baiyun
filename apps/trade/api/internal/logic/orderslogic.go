// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	pb "baiyun/apps/trade/rpc/trade"
	"baiyun/pkg/ctxdata"

	"baiyun/apps/trade/api/internal/svc"
	"baiyun/apps/trade/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type OrdersLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OrdersLogic {
	return &OrdersLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *OrdersLogic) Orders(req *types.Query) (resp *types.OrderPage, err error) {
	id, e := ctxdata.GetUserID(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Trade.Orders(l.ctx, &pb.Query{ActorId: id, Before: req.Before, Role: req.Role, Id: req.Id})
	if e != nil {
		return nil, e
	}
	out := &types.OrderPage{List: []types.Order{}}
	for _, n := range v.List {
		out.List = append(out.List, *order(n))
	}
	return out, nil
}
