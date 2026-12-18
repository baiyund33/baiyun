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

type ListGroupHistoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListGroupHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupHistoryLogic {
	return &ListGroupHistoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListGroupHistoryLogic) ListGroupHistory(req *types.ListGroupHistoryReq) (resp *types.ListChatHistoryResp, err error) {
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}
	result, err := l.svcCtx.ImRpc.ListGroupHistory(l.ctx, &imclient.ListGroupHistoryRequest{UserId: userID, GroupId: req.GroupId, BeforeId: req.BeforeId, Limit: req.Limit})
	if err != nil {
		return nil, err
	}
	list := make([]types.ChatMessage, 0, len(result.List))
	for _, message := range result.List {
		list = append(list, types.ChatMessage{Id: message.GetId(), GroupId: message.GetGroupId(), FromUserId: message.GetFromUserId(), Content: message.GetContent(), SentAt: message.GetSentAt()})
	}
	return &types.ListChatHistoryResp{List: list, NextCursor: result.NextCursor, HasMore: result.HasMore}, nil
}
