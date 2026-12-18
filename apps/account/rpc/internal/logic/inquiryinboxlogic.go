package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type InquiryInboxLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewInquiryInboxLogic(ctx context.Context, svcCtx *svc.ServiceContext) *InquiryInboxLogic {
	return &InquiryInboxLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *InquiryInboxLogic) InquiryInbox(in *account.InquiryQuery) (*account.InquiryList, error) {
	if in.ActorId <= 0 || in.Before < 0 || in.ThreadId != 0 || in.AccountId != 0 {
		return nil, invalid()
	}
	return inquiryResult(l.svcCtx.Store.Inbox(l.ctx, in))
}
