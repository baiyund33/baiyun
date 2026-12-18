// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CouponDetailLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCouponDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CouponDetailLogic {
	return &CouponDetailLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CouponDetailLogic) CouponDetail(req *types.IdReq) (resp *types.Coupon, err error) {
	if req.Id < 1 {
		return nil, status.Error(codes.InvalidArgument, "无效的活动 ID")
	}
	v, e := page(l.ctx, l.svcCtx, &types.PageReq{PageNo: 1, PageSize: 1, CouponId: req.Id}, "admin")
	if e != nil {
		return nil, e
	}
	if len(v.List) == 0 {
		return nil, status.Error(codes.NotFound, "活动不存在")
	}
	return &v.List[0], nil
}
