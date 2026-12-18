package logic

import (
	"context"

	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateLogic {
	return &CreateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateLogic) Create(in *trade.CreateRequest) (*trade.Order, error) {
	if e := auth(l.ctx, l.svcCtx, in.ActorId); e != nil {
		return nil, e
	}
	if !requestKey.MatchString(in.RequestId) || in.AccountId <= 0 || in.OriginalFen <= 0 || in.ExpectedFen < 0 || in.ExpectedFen > in.OriginalFen || len(in.UserCouponIds) > 2 {
		return nil, invalid()
	}
	for _, id := range in.UserCouponIds {
		if id <= 0 {
			return nil, invalid()
		}
	}
	return result(l.svcCtx.Store.Create(l.ctx, in))
}
