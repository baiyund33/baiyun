package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ListGroupsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupsLogic {
	return &ListGroupsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *ListGroupsLogic) ListGroups(in *social.ListGroupsRequest) (*social.ListGroupsResponse, error) {
	limit := int64(in.GetLimit())
	if limit == 0 {
		limit = 20
	}
	if in.GetUserId() <= 0 || in.GetBeforeId() < 0 || limit < 1 || limit > 50 {
		return nil, status.Error(codes.InvalidArgument, "分页参数无效")
	}
	records, err := l.svcCtx.Groups.List(l.ctx, in.GetUserId(), in.GetBeforeId(), limit+1)
	if err != nil {
		return nil, groupError(err)
	}
	more := len(records) > int(limit)
	if more {
		records = records[:limit]
	}
	list := make([]*social.GroupInfo, 0, len(records))
	for _, record := range records {
		list = append(list, groupInfo(record))
	}
	cursor := int64(0)
	if more {
		cursor = records[len(records)-1].Id
	}
	return &social.ListGroupsResponse{List: list, HasMore: more, NextCursor: cursor}, nil
}
