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

type MarkMessagesReadLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMarkMessagesReadLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkMessagesReadLogic {
	return &MarkMessagesReadLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *MarkMessagesReadLogic) MarkMessagesRead(
	req *types.MarkMessagesReadReq,
) (*types.MarkMessagesReadResp, error) {
	// 阅读者身份来自JWT，不能由客户端指定。
	userID, err := ctxdata.GetUserID(l.ctx)
	if err != nil {
		return nil, err
	}

	// RPC负责校验消息ID、消息归属，并更新已读状态。
	result, err := l.svcCtx.ImRpc.MarkMessagesRead(
		l.ctx,
		&imclient.MarkMessagesReadRequest{
			UserId:       userID,
			FriendUserId: req.FriendUserId,
			MessageIds:   req.MessageIds,
		},
	)
	if err != nil {
		return nil, err
	}

	return &types.MarkMessagesReadResp{
		UpdatedCount: result.GetUpdatedCount(),
	}, nil
}
