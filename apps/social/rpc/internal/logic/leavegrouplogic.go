package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type LeaveGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLeaveGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LeaveGroupLogic {
	return &LeaveGroupLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *LeaveGroupLogic) LeaveGroup(in *social.GroupActorRequest) (*social.GroupActionResponse, error) {
	if err := groupActor(in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, err
	}
	if err := l.svcCtx.Groups.Leave(l.ctx, in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, groupError(err)
	}
	return &social.GroupActionResponse{GroupId: in.GetGroupId()}, nil
}
