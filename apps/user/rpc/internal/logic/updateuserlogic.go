package logic

import (
	"baiyun/apps/user/rpc/models"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"
	"context"
	"errors"
	"strings"

	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/user"

	"baiyun/pkg/pgstore"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type UpdateUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateUserLogic {
	return &UpdateUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateUserLogic) UpdateUser(in *user.UpdateUserRequest) (*user.UpdateUserResponse, error) {
	name := strings.TrimSpace(in.GetName())
	phone := strings.TrimSpace(in.GetPhone())
	if in.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "id 必须大于0")
	}
	u, err := l.svcCtx.UserModel.FindOne(l.ctx, in.GetId())

	if errors.Is(err, models.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "用户不存在")
	}
	if err != nil {
		return nil, err
	}

	if err := l.svcCtx.UserModel.UpdateFields(
		l.ctx, u.Id, name, phone,
	); err != nil {
		if pgstore.IsUniqueViolation(err) {
			return nil, status.Error(codes.AlreadyExists, "手机号已被使用")
		}
		return nil, status.Error(codes.Internal, "修改用户失败")
	}
	if name != "" && name != u.Name {
		if l.svcCtx.ProfileProducer != nil {
			event, err := profileevent.NewEvent(profileevent.TypeUpdated, u.Id)
			if err != nil {
				l.Errorf("构造用户改名事件失败，userId=%d，将依靠读缓存TTL兜底: %v", u.Id, err)
			} else if err := l.svcCtx.ProfileProducer.Publish(l.ctx, event); err != nil {
				// 数据库已提交，不能改判业务失败；记录告警并由好友列表 60s TTL 兜底过期。
				l.Errorf("发布用户改名事件失败，userId=%d，将依靠读缓存TTL兜底: %v", u.Id, err)
			}
		} else {
			l.svcCtx.ReadCache.Invalidate(l.ctx, readcache.Profiles)
		}
	}
	return &user.UpdateUserResponse{Id: u.Id}, nil
}
