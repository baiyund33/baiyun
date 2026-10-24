package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetGroupRecipientsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetGroupRecipientsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetGroupRecipientsLogic {
	return &GetGroupRecipientsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *GetGroupRecipientsLogic) GetGroupRecipients(in *social.GroupActorRequest) (*social.GetGroupRecipientsResponse, error) {
	if err := groupActor(in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, err
	}
	_, members, err := l.svcCtx.Groups.Members(l.ctx, in.GetUserId(), in.GetGroupId())
	if err != nil {
		return nil, groupError(err)
	}
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.UserId)
	}
	return &social.GetGroupRecipientsResponse{UserIds: ids}, nil
}
