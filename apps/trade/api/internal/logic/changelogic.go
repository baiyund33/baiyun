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

type ChangeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewChangeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeLogic {
	return &ChangeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ChangeLogic) Change(req *types.ChangeReq) (resp *types.Order, err error) {
	id, e := ctxdata.GetUserID(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Trade.Change(l.ctx, &pb.ChangeRequest{ActorId: id, Id: req.Id, Action: req.Action})
	if e != nil {
		return nil, e
	}
	return order(v), nil
}
