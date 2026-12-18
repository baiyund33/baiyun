package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type InquiryHistoryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewInquiryHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *InquiryHistoryLogic {
	return &InquiryHistoryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *InquiryHistoryLogic) InquiryHistory(in *account.InquiryQuery) (*account.InquiryLog, error) {
	if in.ActorId <= 0 || in.Before < 0 || !validTarget(in.ThreadId, in.AccountId) {
		return nil, invalid()
	}
	return inquiryResult(l.svcCtx.Store.History(l.ctx, in))
}
