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

type HistoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HistoryLogic {
	return &HistoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *HistoryLogic) History(req *types.InquiryQuery) (resp *types.InquiryLog, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Account.InquiryHistory(l.ctx, &pb.InquiryQuery{ActorId: uid, ThreadId: req.ThreadId, AccountId: req.AccountId, Before: req.Before})
	if e != nil {
		return nil, e
	}
	resp = &types.InquiryLog{Thread: thread(v.Thread), Messages: []types.InquiryMessage{}}
	for _, m := range v.Messages {
		resp.Messages = append(resp.Messages, types.InquiryMessage{Id: m.Id, ThreadId: m.ThreadId, AccountId: m.AccountId, FromUserId: m.FromUserId, ToUserId: m.ToUserId, Content: m.Content, SentAt: m.SentAt})
	}
	return resp, nil
}
