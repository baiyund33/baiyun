// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	pb "baiyun/apps/account/rpc/account"

	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type BlockLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewBlockLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BlockLogic {
	return &BlockLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *BlockLogic) Block(req *types.BlockReq) (resp *types.Thread, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Account.BlockInquiry(l.ctx, &pb.InquiryBlock{ActorId: uid, ThreadId: req.ThreadId, Blocked: req.Blocked})
	if e != nil {
		return nil, e
	}
	t := thread(v)
	return &t, nil
}
