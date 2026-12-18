package logic

import (
	"baiyun/pkg/readcache"
	"context"

	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DeleteFriendLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteFriendLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteFriendLogic {
	return &DeleteFriendLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeleteFriendLogic) DeleteFriend(in *social.DeleteFriendRequest) (*social.DeleteFriendResponse, error) {
	userId := in.UserId
	friendUserId := in.FriendUserId
	if userId <= 0 || friendUserId <= 0 {
		return nil, status.Error(codes.InvalidArgument, "用户ID和好友用户ID必须大于0")
	}
	if userId == friendUserId {
		return nil, status.Error(codes.InvalidArgument, "不能删除自己")
	}
	// 先建立围栏，禁止并发回源将删除前的允许结果重新放入缓存。
	change, err := l.svcCtx.PermissionCache.BeginChange(l.ctx, userId, friendUserId)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "暂时无法安全更新好友关系，请稍后重试")
	}
	deleted, err := l.svcCtx.FriendModel.DeleteByUserID(l.ctx, userId, friendUserId)
	if err != nil {
		change.Uncertain()
		return nil, status.Error(codes.Internal, "删除好友失败")
	}
	// 已确认数据库结果；解除失败时围栏保留，读权限继续查库。
	_ = change.Complete(l.ctx)
	if !deleted {
		return nil, status.Error(codes.NotFound, "好友关系不存在")
	}
	// 单向删除只影响操作者的列表；对方保留的关系不失效。
	l.svcCtx.ReadCache.Invalidate(l.ctx, readcache.Friends(userId))
	return &social.DeleteFriendResponse{
		FriendUserId: friendUserId,
	}, nil
}
