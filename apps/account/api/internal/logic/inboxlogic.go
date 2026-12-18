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

type InboxLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewInboxLogic(ctx context.Context, svcCtx *svc.ServiceContext) *InboxLogic {
	return &InboxLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *InboxLogic) Inbox(req *types.InquiryQuery) (resp []types.Thread, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Account.InquiryInbox(l.ctx, &pb.InquiryQuery{ActorId: uid, Before: req.Before})
	if e != nil {
		return nil, e
	}
	resp = make([]types.Thread, 0, len(v.Threads))
	for _, t := range v.Threads {
		resp = append(resp, thread(t))
	}
	return resp, nil
}
