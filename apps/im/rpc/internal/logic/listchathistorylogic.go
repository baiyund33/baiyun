package logic

import (
	"context"
	"fmt"

	"baiyun/apps/im/rpc/im"
	"baiyun/apps/im/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type ListChatHistoryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListChatHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChatHistoryLogic {
	return &ListChatHistoryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListChatHistoryLogic) ListChatHistory(in *im.ListChatHistoryRequest) (*im.ListChatHistoryResponse, error) {
	userID := in.GetUserId()
	friendID := in.GetFriendUserId()
	beforeID := in.GetBeforeId() // 更早消息的光标
	limit := int64(in.GetLimit())

	if userID <= 0 || friendID <= 0 || userID == friendID {
		return nil, status.Error(codes.InvalidArgument, "聊天双方ID无效")
	}

	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return nil, status.Error(codes.InvalidArgument, "每次查询数量必须为1至50")
	}

	if beforeID != "" {
		// 将24位十六进制字符串转换为 bson.ObjectID；格式不正确则返回错误，忽略转换后的 ObjectID，因为这里只检查格式
		// bson.ObjectID是一个长度为12的字节数组，
		if _, err := bson.ObjectIDFromHex(beforeID); err != nil {
			return nil, status.Error(codes.InvalidArgument, "分页游标无效")
		}
	}

	// 与保存消息时使用相同规则生成会话ID。
	first, second := userID, friendID
	if first > second {
		first, second = second, first
	}
	// 生成类似 17_18的会话Id
	conversationID := fmt.Sprintf("%d_%d", first, second)

	// 多查一条，判断是否还有下一页。
	records, err := l.svcCtx.ChatLogModel.ListByConversation(
		l.ctx, conversationID, beforeID, limit+1,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询聊天历史失败")
	}
	// 判断是否还有下一条
	hasMore := len(records) > int(limit)
	if hasMore {
		// 只保留本页需要的消息，多查的一条仅用于判断是否还有下一页。
		records = records[:int(limit)]
	}

	list := make([]*im.ChatMessage, 0, len(records))
	for _, record := range records {
		list = append(list, &im.ChatMessage{
			// Hex() 把 MongoDB 的 ObjectID 转换成 24 位十六进制字符串。
			Id:         record.ID.Hex(),
			FromUserId: record.FromUserID,
			ToUserId:   record.ToUserID,
			Content:    record.Content,
			SentAt:     record.SentAt,
			ReadAt:     record.ReadAt, // 接收方阅读这条消息的时间，0表示未读。
		})
	}

	nextCursor := ""
	// 如果还有下一页，以本页最后一条消息的 ID 作为游标，下次查询比它更旧的消息。
	if hasMore {
		nextCursor = records[len(records)-1].ID.Hex()
	}

	return &im.ListChatHistoryResponse{
		List:       list,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}
