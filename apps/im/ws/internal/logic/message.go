package logic

import (
	"errors"
	"strings"
	"unicode/utf8"

	"baiyun/apps/im/ws/internal/types"
)

// ValidateSendMessage 校验消息目标和正文，不负责发送。
func ValidateSendMessage(userID int64, req *types.SendMessageRequest) error {
	if userID <= 0 {
		return errors.New("登录身份无效")
	}
	if req == nil {
		return errors.New("消息不能为空")
	}

	targets := 0
	for _, id := range []int64{req.GroupID, req.ToUserID, req.InquiryID, req.InquiryAccountID} {
		if id < 0 {
			return errors.New("聊天目标无效")
		}
		if id > 0 {
			targets++
		}
	}
	if targets != 1 {
		return errors.New("必须且只能指定一个聊天目标")
	}

	if req.GroupID == 0 && req.ToUserID == userID {
		return errors.New("暂不支持给自己发送消息")
	}

	if strings.TrimSpace(req.Content) == "" {
		return errors.New("消息内容不能为空")
	}

	if utf8.RuneCountInString(req.Content) > 1000 {
		return errors.New("消息内容不能超过1000个字符")
	}

	return nil
}
