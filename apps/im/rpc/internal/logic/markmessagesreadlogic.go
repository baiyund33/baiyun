package logic

import (
	"context"

	"baiyun/apps/im/rpc/im"
	"baiyun/apps/im/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MarkMessagesReadLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewMarkMessagesReadLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkMessagesReadLogic {
	return &MarkMessagesReadLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 标记消息已读
func (l *MarkMessagesReadLogic) MarkMessagesRead(
	in *im.MarkMessagesReadRequest,
) (*im.MarkMessagesReadResponse, error) {
	userID := in.GetUserId()         // 阅读消息的人。
	friendID := in.GetFriendUserId() // 给他发送消息的人。
	messageIDs := in.GetMessageIds()

	if userID <= 0 || friendID <= 0 || userID == friendID {
		return nil, status.Error(codes.InvalidArgument, "用户ID无效")
	}
	if len(messageIDs) == 0 || len(messageIDs) > 100 {
		return nil, status.Error(codes.InvalidArgument, "每次只能标记1至100条消息")
	}

	// 将字符串ID转换为MongoDB主键，并去除重复ID。
	ids := make([]bson.ObjectID, 0, len(messageIDs))
	seen := make(map[bson.ObjectID]struct{}, len(messageIDs))

	for _, messageID := range messageIDs {
		id, err := bson.ObjectIDFromHex(messageID)
		if err != nil || id.IsZero() {
			return nil, status.Error(codes.InvalidArgument, "消息ID无效")
		}

		if _, exists := seen[id]; exists {
			continue
		}

		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	records, err := l.svcCtx.ChatLogModel.ListByIDs(l.ctx, ids)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询消息失败")
	}

	// 数据库只返回实际存在的记录，数量不同说明有消息不存在。
	if len(records) != len(ids) {
		return nil, status.Error(codes.NotFound, "消息不存在或不属于当前会话")
	}

	// 整批校验完成后才更新，防止将其他人的消息标记为已读。
	for _, record := range records {
		if record == nil {
			return nil, status.Error(codes.Internal, "消息数据异常")
		}
		if record.FromUserID != friendID || record.ToUserID != userID {
			return nil, status.Error(codes.NotFound, "消息不存在或不属于当前会话")
		}
	}

	updated, err := l.svcCtx.ChatLogModel.MarkRead(
		l.ctx, userID, friendID, ids,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "标记已读失败")
	}

	return &im.MarkMessagesReadResponse{
		UpdatedCount: updated,
	}, nil
}
