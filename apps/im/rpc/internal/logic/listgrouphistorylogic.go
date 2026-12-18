package logic

import (
	"baiyun/apps/social/rpc/socialclient"
	"context"
	"fmt"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/im/rpc/im"
	"baiyun/apps/im/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListGroupHistoryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListGroupHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupHistoryLogic {
	return &ListGroupHistoryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListGroupHistoryLogic) ListGroupHistory(in *im.ListGroupHistoryRequest) (*im.ListChatHistoryResponse, error) {
	userID, groupID := in.GetUserId(), in.GetGroupId()
	limit := int64(in.GetLimit())
	if limit == 0 {
		limit = 20
	}
	if userID <= 0 || groupID <= 0 || limit < 1 || limit > 50 {
		return nil, status.Error(codes.InvalidArgument, "群ID、用户ID或分页数量无效")
	}
	if in.GetBeforeId() != "" {
		if _, err := bson.ObjectIDFromHex(in.GetBeforeId()); err != nil {
			return nil, status.Error(codes.InvalidArgument, "分页游标无效")
		}
	}
	// 退出或解散后不能继续读取历史；新成员允许查看该群既往历史。
	if _, err := l.svcCtx.SocialRpc.GetGroupRecipients(l.ctx, &socialclient.GroupActorRequest{UserId: userID, GroupId: groupID}); err != nil {
		return nil, err
	}
	records, err := l.svcCtx.ChatLogModel.ListByConversation(l.ctx, fmt.Sprintf("group_%d", groupID), in.GetBeforeId(), limit+1)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询群消息失败")
	}
	more := len(records) > int(limit)
	if more {
		records = records[:limit]
	}
	list := make([]*im.ChatMessage, 0, len(records))
	for _, record := range records {
		if record == nil || record.GroupID != groupID || record.FromUserID <= 0 {
			return nil, status.Error(codes.Internal, "群消息数据异常")
		}
		list = append(list, &im.ChatMessage{Id: record.ID.Hex(), GroupId: groupID, FromUserId: record.FromUserID, Content: record.Content, SentAt: record.SentAt})
	}
	cursor := ""
	if more {
		cursor = records[len(records)-1].ID.Hex()
	}
	return &im.ListChatHistoryResponse{List: list, HasMore: more, NextCursor: cursor}, nil
}
