package logic

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/ctxdata"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListGroupsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupsLogic {
	return &ListGroupsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *ListGroupsLogic) ListGroups(req *types.ListGroupsReq) (*types.ListGroupsResp, error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.SocialRpc.ListGroups(l.ctx, &socialclient.ListGroupsRequest{UserId: userID, BeforeId: req.BeforeId, Limit: req.Limit})
	if err != nil {
		return nil, err
	}
	list := make([]types.GroupInfo, 0, len(result.List))
	for _, group := range result.List {
		list = append(list, apiGroup(group))
	}
	return &types.ListGroupsResp{List: list, NextCursor: result.NextCursor, HasMore: result.HasMore}, nil
}
