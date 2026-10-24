package logic

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/ctxdata"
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
func (l *LeaveGroupLogic) LeaveGroup(req *types.GroupActorReq) (*types.GroupActionResp, error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.SocialRpc.LeaveGroup(l.ctx, &socialclient.GroupActorRequest{UserId: userID, GroupId: req.GroupId})
	if err != nil {
		return nil, err
	}
	return &types.GroupActionResp{GroupId: result.GroupId}, nil
}
