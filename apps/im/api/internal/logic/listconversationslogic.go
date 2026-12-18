// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"baiyun/apps/im/rpc/imclient"
	"baiyun/pkg/ctxdata"
	"context"

	"baiyun/apps/im/api/internal/svc"
	"baiyun/apps/im/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ListConversationsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListConversationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListConversationsLogic {
	return &ListConversationsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListConversationsLogic) ListConversations(
	req *types.ListConversationsReq,
) (resp *types.ListConversationsResp, err error) {
	// 当前身份来自JWT，不接受客户端指定用户ID。
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}

	result, err := l.svcCtx.ImRpc.ListConversations(
		l.ctx,
		&imclient.ListConversationsRequest{
			UserId:   userID,
			BeforeId: req.BeforeId,
			Limit:    req.Limit,
		},
	)
	if err != nil {
		return nil, err
	}

	// 空列表序列化为[]，方便前端处理。
	list := make([]types.Conversation, 0, len(result.List))

	for _, record := range result.List {
		if record == nil || record.LastMessage == nil {
			return nil, status.Error(codes.Internal, "会话数据异常")
		}

		message := record.LastMessage

		list = append(list, types.Conversation{
			ConversationId: record.ConversationId,
			PeerUserId:     record.PeerUserId,
			Name:           record.Name,
			UnreadCount:    record.UnreadCount,
			LastMessage: types.ChatMessage{
				Id:         message.Id,
				FromUserId: message.FromUserId,
				ToUserId:   message.ToUserId,
				Content:    message.Content,
				SentAt:     message.SentAt,
				ReadAt:     message.ReadAt,
			},
		})
	}

	return &types.ListConversationsResp{
		List:       list,
		NextCursor: result.NextCursor,
		HasMore:    result.HasMore,
	}, nil
}
