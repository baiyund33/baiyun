package logic

import (
	"errors"
	"time"

	"baiyun/apps/social/rpc/socialclient"
)

// CheckChatPermission 检查当前发送人是否可以给目标用户发消息。
func (l *WsConnectLogic) CheckChatPermission(
	fromID, toID int64,
) error {
	started := time.Now()
	result, err := l.svcCtx.SocialRpc.CheckChatPermission(
		l.ctx,
		&socialclient.CheckChatPermissionRequest{
			FromUserId: fromID,
			ToUserId:   toID,
		},
	)
	l.svcCtx.Diagnostics.Observe("permission_rpc", started, err != nil || result == nil)
	if err != nil {
		return errors.New("暂时无法检查聊天权限，请稍后重试")
	}
	if result == nil {
		return errors.New("聊天权限响应异常")
	}
	if !result.Allowed {
		return errors.New("双方好友关系已解除或尚未建立，不能发送消息")
	}

	return nil
}
