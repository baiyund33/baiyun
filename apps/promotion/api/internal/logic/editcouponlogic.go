// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "baiyun/apps/promotion/rpc/promotion"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type EditCouponLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewEditCouponLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EditCouponLogic {
	return &EditCouponLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *EditCouponLogic) EditCoupon(req *types.EditReq) (resp *types.Result, err error) {
	uid, e := actor(l.ctx)
	if e != nil {
		return nil, e
	}
	if req.Id < 1 {
		return nil, status.Error(codes.InvalidArgument, "无效的活动 ID")
	}
	return result(l.svcCtx.Promotion.SaveDraft(l.ctx, &pb.DraftRequest{ActorId: uid, Coupon: draft(req.Id, &req.Draft)}))
}
