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
)

type ListChatHistoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListChatHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChatHistoryLogic {
	return &ListChatHistoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListChatHistoryLogic) ListChatHistory(req *types.ListChatHistoryReq) (resp *types.ListChatHistoryResp, err error) {
	// 当前用户身份来自JWT，不接受客户端指定。
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}

	result, err := l.svcCtx.ImRpc.ListChatHistory(
		l.ctx,
		&imclient.ListChatHistoryRequest{
			UserId:       userID,
			FriendUserId: req.FriendUserId,
			BeforeId:     req.BeforeId,
			Limit:        req.Limit,
		},
	)
	if err != nil {
		return nil, err
	}

	list := make([]types.ChatMessage, 0, len(result.List))
	for _, record := range result.List {
		list = append(list, types.ChatMessage{
			Id:         record.Id,
			FromUserId: record.FromUserId,
			ToUserId:   record.ToUserId,
			Content:    record.Content,
			SentAt:     record.SentAt,
			ReadAt:     record.ReadAt,
		})
	}

	return &types.ListChatHistoryResp{
		List:       list,
		NextCursor: result.NextCursor,
		HasMore:    result.HasMore,
	}, nil
}
