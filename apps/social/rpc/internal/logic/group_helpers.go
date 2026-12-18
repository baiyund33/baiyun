package logic

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/social/rpc/social"
	"baiyun/apps/user/rpc/userclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func groupActor(userID, groupID int64) error {
	if userID <= 0 || groupID <= 0 {
		return status.Error(codes.InvalidArgument, "用户ID和群ID必须大于0")
	}
	return nil
}
func groupIDs(owner int64, ids []int64, allowEmpty bool) ([]int64, error) {
	if owner <= 0 || len(ids) > 20 || (!allowEmpty && len(ids) == 0) {
		return nil, status.Error(codes.InvalidArgument, "每次最多邀请20位好友")
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || id == owner {
			return nil, status.Error(codes.InvalidArgument, "成员ID无效或包含自己")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}
func groupInfo(group *models.ChatGroup) *social.GroupInfo {
	return &social.GroupInfo{Id: group.Id, Name: group.Name, OwnerUserId: group.OwnerUserId, CreatedAt: group.CreatedAt.Unix()}
}
func groupError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, models.ErrGroupNotFound):
		return status.Error(codes.NotFound, "群不存在或已解散")
	case errors.Is(err, models.ErrGroupDenied):
		return status.Error(codes.PermissionDenied, "你不是该群成员")
	case errors.Is(err, models.ErrGroupOwnerRequired):
		return status.Error(codes.PermissionDenied, "只有群主可以操作")
	case errors.Is(err, models.ErrGroupOwnerCannotLeave):
		return status.Error(codes.FailedPrecondition, "群主不能直接退出，请先解散群")
	case errors.Is(err, models.ErrGroupFull):
		return status.Error(codes.ResourceExhausted, "每个群最多100位成员")
	default:
		return status.Error(codes.Internal, "群数据操作失败")
	}
}
func groupNames(ctx context.Context, svcCtx *svc.ServiceContext, ids []int64, requireAll bool) (map[int64]string, error) {
	result, err := svcCtx.UserRpc.GetUsers(ctx, &userclient.GetUsersRequest{Ids: ids})
	if err != nil {
		return nil, status.Error(codes.Unavailable, "用户服务暂不可用")
	}
	names := make(map[int64]string, len(ids))
	for _, user := range result.GetUsers() {
		if user != nil {
			names[user.Id] = user.Name
		}
	}
	for _, id := range ids {
		if _, ok := names[id]; !ok {
			if requireAll {
				return nil, status.Error(codes.NotFound, "用户不存在")
			}
			names[id] = fmt.Sprintf("用户 %d", id)
		}
	}
	return names, nil
}
func validateGroupInvitees(ctx context.Context, svcCtx *svc.ServiceContext, owner int64, ids []int64) error {
	if _, err := groupNames(ctx, svcCtx, append([]int64{owner}, ids...), true); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	allowed, err := svcCtx.FriendModel.AreMutualFriends(ctx, owner, ids)
	if err != nil {
		return status.Error(codes.Internal, "查询好友关系失败")
	}
	if !allowed {
		return status.Error(codes.PermissionDenied, "只能邀请与你互为好友的用户")
	}
	return nil
}
