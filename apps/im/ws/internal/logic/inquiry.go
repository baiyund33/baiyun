package logic

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/rpc/accountclient"
	"baiyun/apps/im/ws/internal/types"
)

type inquiryEvent struct {
	Type      string `json:"type"`
	ID        int64  `json:"id"`
	ThreadID  int64  `json:"threadId"`
	AccountID int64  `json:"accountId"`
	From      int64  `json:"fromUserId"`
	To        int64  `json:"toUserId"`
	Content   string `json:"content"`
	SentAt    int64  `json:"sentAt"`
	Delivery  string `json:"delivery,omitempty"`
}

func (l *WsConnectLogic) sendInquiry(from int64, req *types.SendMessageRequest) ([]byte, error) {
	if l.svcCtx.AccountRpc == nil {
		return nil, errors.New("商品咨询尚未启用")
	}
	ctx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
	defer cancel()
	m, e := l.svcCtx.AccountRpc.SendInquiry(ctx, &accountclient.InquirySend{ActorId: from, AccountId: req.InquiryAccountID, ThreadId: req.InquiryID, Content: req.Content})
	if e != nil {
		switch status.Code(e) {
		case codes.NotFound, codes.PermissionDenied:
			return nil, errors.New("无权咨询、商品不可售或会话已屏蔽")
		case codes.ResourceExhausted:
			return nil, errors.New("发送过快，请稍后重试")
		case codes.InvalidArgument:
			return nil, errors.New("咨询内容或目标无效")
		}
		return nil, errors.New("未确认发送结果，请先刷新咨询记录")
	}
	if m == nil || m.FromUserId != from || m.ToUserId <= 0 || m.ToUserId == from || m.Id <= 0 || m.ThreadId <= 0 ||
		(req.InquiryID > 0 && req.InquiryID != m.ThreadId) || (req.InquiryAccountID > 0 && req.InquiryAccountID != m.AccountId) {
		return nil, errors.New("咨询响应无效")
	}
	// 只有商品服务确认已提交消息后才推送。收件人不能由客户端指定。
	event := inquiryEvent{Type: "inquiry", ID: m.Id, ThreadID: m.ThreadId, AccountID: m.AccountId, From: from, To: m.ToUserId, Content: m.Content, SentAt: m.SentAt}
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	event.Delivery = "stored"
	targets := l.svcCtx.Connections.Get(m.ToUserId)
	if l.svcCtx.InquiryConnections != nil {
		targets = append(targets, l.svcCtx.InquiryConnections.Get(m.ToUserId)...)
	}
	for _, client := range targets {
		if err := client.SendContext(ctx, websocket.TextMessage, data); err == nil {
			event.Delivery = "forwarded"
		} else if ctx.Err() == nil {
			_ = client.Close()
		}
	}
	return json.Marshal(event)
}
