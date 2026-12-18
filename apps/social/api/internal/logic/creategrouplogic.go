package logic

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/ctxdata"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type CreateGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateGroupLogic {
	return &CreateGroupLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *CreateGroupLogic) CreateGroup(req *types.CreateGroupReq) (*types.CreateGroupResp, error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.SocialRpc.CreateGroup(l.ctx, &socialclient.CreateGroupRequest{UserId: userID, Name: req.Name, MemberIds: req.MemberIds})
	if err != nil {
		return nil, err
	}
	return &types.CreateGroupResp{Group: apiGroup(result.GetGroup())}, nil
}
