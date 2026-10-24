package logic

import (
	"baiyun/apps/social/api/internal/types"
	"baiyun/apps/social/rpc/socialclient"
)

func apiGroup(group *socialclient.GroupInfo) types.GroupInfo {
	return types.GroupInfo{Id: group.GetId(), Name: group.GetName(), OwnerUserId: group.GetOwnerUserId(), CreatedAt: group.GetCreatedAt()}
}
