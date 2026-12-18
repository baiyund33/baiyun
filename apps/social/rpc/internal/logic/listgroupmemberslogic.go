package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListGroupMembersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListGroupMembersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupMembersLogic {
	return &ListGroupMembersLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *ListGroupMembersLogic) ListGroupMembers(in *social.GroupActorRequest) (*social.ListGroupMembersResponse, error) {
	if err := groupActor(in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, err
	}
	group, records, err := l.svcCtx.Groups.Members(l.ctx, in.GetUserId(), in.GetGroupId())
	if err != nil {
		return nil, groupError(err)
	}
	ids := make([]int64, 0, len(records))
	for _, member := range records {
		ids = append(ids, member.UserId)
	}
	names, err := groupNames(l.ctx, l.svcCtx, ids, false)
	if err != nil {
		return nil, err
	}
	list := make([]*social.GroupMemberInfo, 0, len(records))
	for _, member := range records {
		list = append(list, &social.GroupMemberInfo{UserId: member.UserId, Name: names[member.UserId], Role: int32(member.Role), JoinedAt: member.CreatedAt.Unix()})
	}
	return &social.ListGroupMembersResponse{Group: groupInfo(group), List: list}, nil
}
