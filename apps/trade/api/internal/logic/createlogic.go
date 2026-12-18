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

type CreateLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateLogic {
	return &CreateLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateLogic) Create(req *types.CreateReq) (resp *types.Order, err error) {
	id, e := ctxdata.GetUserID(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Trade.Create(l.ctx, &pb.CreateRequest{ActorId: id, AccountId: req.AccountId, UserCouponIds: req.UserCouponIds, ExpectedFen: req.ExpectedFen, OriginalFen: req.OriginalFen, RequestId: req.RequestId})
	if e != nil {
		return nil, e
	}
	return order(v), nil
}
