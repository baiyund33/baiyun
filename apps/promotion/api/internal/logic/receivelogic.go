// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	pb "baiyun/apps/promotion/rpc/promotion"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReceiveLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewReceiveLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReceiveLogic {
	return &ReceiveLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ReceiveLogic) Receive(req *types.IdReq) (resp *types.Result, err error) {
	uid, e := actor(l.ctx)
	if e != nil {
		return nil, e
	}
	return result(l.svcCtx.Promotion.Claim(l.ctx, &pb.ClaimRequest{ActorId: uid, CouponId: req.Id}))
}
