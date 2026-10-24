package logic

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/ctxdata"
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
func (l *ListGroupMembersLogic) ListGroupMembers(req *types.GroupActorReq) (*types.ListGroupMembersResp, error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.SocialRpc.ListGroupMembers(l.ctx, &socialclient.GroupActorRequest{UserId: userID, GroupId: req.GroupId})
	if err != nil {
		return nil, err
	}
	list := make([]types.GroupMemberInfo, 0, len(result.List))
	for _, member := range result.List {
		list = append(list, types.GroupMemberInfo{UserId: member.UserId, Name: member.Name, Role: member.Role, JoinedAt: member.JoinedAt})
	}
	return &types.ListGroupMembersResp{Group: apiGroup(result.GetGroup()), List: list}, nil
}
