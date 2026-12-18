package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"context"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"
	"unicode/utf8"
)

type CreateGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateGroupLogic {
	return &CreateGroupLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}
func (l *CreateGroupLogic) CreateGroup(in *social.CreateGroupRequest) (*social.CreateGroupResponse, error) {
	name := strings.TrimSpace(in.GetName())
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, status.Error(codes.InvalidArgument, "群名称须为1至64个字符")
	}
	ids, err := groupIDs(in.GetUserId(), in.GetMemberIds(), true)
	if err != nil {
		return nil, err
	}
	if err = validateGroupInvitees(l.ctx, l.svcCtx, in.GetUserId(), ids); err != nil {
		return nil, err
	}
	group, err := l.svcCtx.Groups.Create(l.ctx, in.GetUserId(), name, ids)
	if err != nil {
		return nil, groupError(err)
	}
	return &social.CreateGroupResponse{Group: groupInfo(group)}, nil
}
