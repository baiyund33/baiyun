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

type NoticesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewNoticesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *NoticesLogic {
	return &NoticesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *NoticesLogic) Notices(req *types.Query) (resp *types.NoticePage, err error) {
	id, e := ctxdata.GetUserID(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Trade.Notices(l.ctx, &pb.Query{ActorId: id, Before: req.Before, Role: req.Role, Id: req.Id})
	if e != nil {
		return nil, e
	}
	out := &types.NoticePage{List: []types.Notice{}}
	for _, n := range v.List {
		out.List = append(out.List, types.Notice{Id: n.Id, OrderId: n.OrderId, Title: n.Title, Status: n.Status, Reason: n.Reason, CreatedAt: n.CreatedAt, Role: n.Role})
	}
	return out, nil
}
