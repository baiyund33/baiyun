package logic

import (
	"context"
	"strings"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type SendInquiryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendInquiryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendInquiryLogic {
	return &SendInquiryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendInquiryLogic) SendInquiry(in *account.InquirySend) (*account.InquiryMessage, error) {
	in.Content = strings.TrimSpace(in.Content)
	if !validTarget(in.ThreadId, in.AccountId) || in.Content == "" || !validText(in.Content, 1000) {
		return nil, invalid()
	}
	if e := checkUser(l.ctx, l.svcCtx, in.ActorId); e != nil {
		return nil, e
	}
	return inquiryResult(l.svcCtx.Store.SendInquiry(l.ctx, in))
}
