package logic

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/ctxdata"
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
func (l *InviteGroupMembersLogic) InviteGroupMembers(req *types.InviteGroupMembersReq) (*types.GroupActionResp, error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.SocialRpc.InviteGroupMembers(l.ctx, &socialclient.InviteGroupMembersRequest{UserId: userID, GroupId: req.GroupId, MemberIds: req.MemberIds})
	if err != nil {
		return nil, err
	}
	return &types.GroupActionResp{GroupId: result.GroupId}, nil
}
