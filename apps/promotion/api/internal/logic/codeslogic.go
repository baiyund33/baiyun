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

type CodesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CodesLogic {
	return &CodesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CodesLogic) Codes(req *types.PageReq) (resp *types.CodePage, err error) {
	uid, e := actor(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Promotion.ListCodes(l.ctx, &pb.PageRequest{ActorId: uid, CouponId: req.CouponId, PageNo: req.PageNo, PageSize: req.PageSize})
	if e != nil {
		return nil, e
	}
	out := &types.CodePage{Total: v.Total, List: []types.Code{}}
	for _, c := range v.List {
		code := ""
		if !c.Redeemed {
			code = signCode(l.svcCtx.CodeKey, req.CouponId, c.Serial)
		}
		out.List = append(out.List, types.Code{Serial: c.Serial, Code: code, Redeemed: c.Redeemed})
	}
	return out, nil
}
