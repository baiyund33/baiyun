package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type DissolveGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDissolveGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DissolveGroupLogic {
	return &DissolveGroupLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *DissolveGroupLogic) DissolveGroup(in *social.GroupActorRequest) (*social.GroupActionResponse, error) {
	if err := groupActor(in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, err
	}
	if err := l.svcCtx.Groups.Dissolve(l.ctx, in.GetUserId(), in.GetGroupId()); err != nil {
		return nil, groupError(err)
	}
	return &social.GroupActionResponse{GroupId: in.GetGroupId()}, nil
}
