package logic

import (
	"baiyun/apps/user/rpc/models"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"
	"context"
	"errors"

	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/user"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DeleteUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteUserLogic {
	return &DeleteUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeleteUserLogic) DeleteUser(in *user.DeleteUserRequest) (*user.DeleteUserResponse, error) {
	if in.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "id 不能小于等于 0")
	}

	err := l.svcCtx.UserModel.Delete(l.ctx, in.GetId())
	if errors.Is(err, models.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "用户不存在")
	}
	if err != nil {
		return nil, err
	}
	if l.svcCtx.ProfileProducer != nil {
		event, err := profileevent.NewEvent(profileevent.TypeDeleted, in.GetId())
		if err != nil {
			l.Errorf("构造用户删除事件失败，userId=%d，将依靠读缓存TTL兜底: %v", in.GetId(), err)
		} else if err := l.svcCtx.ProfileProducer.Publish(l.ctx, event); err != nil {
			// 数据库已提交，不能改判业务失败；记录告警并由好友列表 60s TTL 兜底过期。
			l.Errorf("发布用户删除事件失败，userId=%d，将依靠读缓存TTL兜底: %v", in.GetId(), err)
		}
	} else {
		l.svcCtx.ReadCache.Invalidate(l.ctx, readcache.Profiles)
	}
	return &user.DeleteUserResponse{Id: in.GetId()}, nil
}
