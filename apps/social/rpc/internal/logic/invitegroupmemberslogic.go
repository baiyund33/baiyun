package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type InviteGroupMembersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewInviteGroupMembersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *InviteGroupMembersLogic {
	return &InviteGroupMembersLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *InviteGroupMembersLogic) InviteGroupMembers(in *social.InviteGroupMembersRequest) (*social.GroupActionResponse, error) {
	if err := groupActor(in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, err
	}
	ids, err := groupIDs(in.GetUserId(), in.GetMemberIds(), false)
	if err != nil {
		return nil, err
	}
	group, _, err := l.svcCtx.Groups.Members(l.ctx, in.GetUserId(), in.GetGroupId())
	if err != nil {
		return nil, groupError(err)
	}
	if group.OwnerUserId != in.GetUserId() {
		return nil, groupError(models.ErrGroupOwnerRequired)
	}
	if err = validateGroupInvitees(l.ctx, l.svcCtx, in.GetUserId(), ids); err != nil {
		return nil, err
	}
	if err = l.svcCtx.Groups.Invite(l.ctx, in.GetUserId(), in.GetGroupId(), ids); err != nil {
		return nil, groupError(err)
	}
	return &social.GroupActionResponse{GroupId: in.GetGroupId()}, nil
}
