package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type BlockInquiryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBlockInquiryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BlockInquiryLogic {
	return &BlockInquiryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *BlockInquiryLogic) BlockInquiry(in *account.InquiryBlock) (*account.InquiryThread, error) {
	if in.ActorId <= 0 || in.ThreadId <= 0 {
		return nil, invalid()
	}
	return inquiryResult(l.svcCtx.Store.Block(l.ctx, in))
}
