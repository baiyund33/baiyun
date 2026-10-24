package logic

import (
	"context"
	"time"

	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CheckChatPermissionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCheckChatPermissionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckChatPermissionLogic {
	return &CheckChatPermissionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CheckChatPermissionLogic) CheckChatPermission(in *social.CheckChatPermissionRequest) (*social.CheckChatPermissionResponse, error) {
	toID := in.GetToUserId()
	fromID := in.GetFromUserId()
	if fromID <= 0 || toID <= 0 {
		return nil, status.Error(
			codes.InvalidArgument, "用户ID必须大于0",
		)
	}
	if fromID == toID {
		return nil, status.Error(
			codes.InvalidArgument, "暂不支持给自己发送消息",
		)
	}
	// 缓存双向关系判断的允许/拒绝结果；回源次数与权限检查次数分开统计。
	checkStarted := time.Now()
	allowed, err := l.svcCtx.PermissionCache.Check(l.ctx, fromID, toID, func(ctx context.Context) (bool, error) {
		started := time.Now()
		allowed, err := l.svcCtx.FriendModel.AreMutualFriends(ctx, fromID, []int64{toID})
		l.svcCtx.Diagnostics.Observe("friend_sql_mutual", started, err != nil)
		return allowed, err
	})
	l.svcCtx.Diagnostics.Observe("permission_check", checkStarted, err != nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "查询聊天权限失败")
	}

	return &social.CheckChatPermissionResponse{
		Allowed: allowed,
	}, nil
}
