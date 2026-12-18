package logic

import (
	"baiyun/apps/user/rpc/userclient"
	"context"
	"fmt"

	"baiyun/apps/im/rpc/im"
	"baiyun/apps/im/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ListConversationsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListConversationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListConversationsLogic {
	return &ListConversationsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListConversationsLogic) ListConversations(
	in *im.ListConversationsRequest,
) (*im.ListConversationsResponse, error) {
	userID := in.GetUserId()
	beforeID := in.GetBeforeId()
	limit := int64(in.GetLimit())

	if userID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "用户ID必须大于0")
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return nil, status.Error(codes.InvalidArgument, "每页数量必须为1至50")
	}
	if beforeID != "" {
		if _, err := bson.ObjectIDFromHex(beforeID); err != nil {
			return nil, status.Error(codes.InvalidArgument, "分页游标无效")
		}
	}

	// 多查一条，用于判断是否还有下一页。
	records, err := l.svcCtx.ChatLogModel.ListRecentConversations(
		l.ctx, userID, beforeID, limit+1,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询会话列表失败")
	}

	hasMore := len(records) > int(limit)
	if hasMore {
		records = records[:int(limit)]
	}

	list := make([]*im.Conversation, 0, len(records))
	peerIDs := make([]int64, 0, len(records))

	// 会话id集合
	conversationIDs := make([]string, 0, len(records))

	for _, record := range records {
		if record == nil || record.ID.IsZero() ||
			record.ConversationID == "" {
			return nil, status.Error(codes.Internal, "会话数据异常")
		}
		if record.FromUserID != userID && record.ToUserID != userID {
			return nil, status.Error(codes.Internal, "会话参与者数据异常")
		}

		// 自己是发送人，对方就是接收人；否则对方是发送人。
		peerID := record.FromUserID
		if record.FromUserID == userID {
			peerID = record.ToUserID
		}
		if peerID <= 0 || peerID == userID {
			return nil, status.Error(codes.Internal, "聊天对象数据异常")
		}

		peerIDs = append(peerIDs, peerID)
		conversationIDs = append(conversationIDs, record.ConversationID)
		list = append(list, &im.Conversation{
			ConversationId: record.ConversationID,
			PeerUserId:     peerID,
			LastMessage: &im.ChatMessage{
				Id:         record.ID.Hex(),
				FromUserId: record.FromUserID,
				ToUserId:   record.ToUserID,
				Content:    record.Content,
				SentAt:     record.SentAt,
				ReadAt:     record.ReadAt, // 接收方阅读这条消息的时间，0表示未读。
			},
		})
	}

	// 一次统计本页所有会话的未读消息，避免每个会话分别查询。
	unreadCounts, err := l.svcCtx.ChatLogModel.CountUnreadByConversations(
		l.ctx, userID, conversationIDs,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询未读消息数量失败")
	}

	// 一次批量查询本页聊天对象的昵称。
	nameMap, err := l.getConversationNames(peerIDs)
	if err != nil {
		return nil, err
	}

	for _, item := range list {
		item.UnreadCount = unreadCounts[item.ConversationId]
		name := nameMap[item.PeerUserId]
		if name == "" {
			// 用户资料不存在时，仍保留已有聊天会话。
			name = fmt.Sprintf("用户 %d", item.PeerUserId)
		}
		item.Name = name
	}

	nextCursor := ""
	if hasMore {
		nextCursor = records[len(records)-1].ID.Hex()
	}

	return &im.ListConversationsResponse{
		List:       list,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// getConversationNames 批量查询昵称，建立“用户ID → 昵称”的对应关系。
func (l *ListConversationsLogic) getConversationNames(
	userIDs []int64,
) (map[int64]string, error) {
	nameMap := make(map[int64]string, len(userIDs))
	if len(userIDs) == 0 {
		return nameMap, nil
	}

	result, err := l.svcCtx.UserRpc.GetUsers(
		l.ctx,
		&userclient.GetUsersRequest{Ids: userIDs},
	)
	if err != nil {
		return nil, err
	}

	for _, user := range result.GetUsers() {
		nameMap[user.GetId()] = user.GetName()
	}
	return nameMap, nil
}
