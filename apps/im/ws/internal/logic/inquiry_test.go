package logic

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"

	pb "baiyun/apps/account/rpc/accountclient"
	"baiyun/apps/im/ws/internal/svc"
	"baiyun/apps/im/ws/internal/types"
)

type inquiryStub struct {
	pb.Account
	msg *pb.InquiryMessage
	err error
}

func (s inquiryStub) SendInquiry(context.Context, *pb.InquirySend, ...grpc.CallOption) (*pb.InquiryMessage, error) {
	return s.msg, s.err
}
func TestInquiryFailsClosed(t *testing.T) {
	// 不提供社交、Mongo 或连接对象，任何误入单聊或推送的行为都会令测试失败。
	for _, client := range []pb.Account{nil, inquiryStub{err: errors.New("offline")}, inquiryStub{}, inquiryStub{msg: &pb.InquiryMessage{Id: 1, ThreadId: 7, FromUserId: 15, ToUserId: 17}}} {
		l := NewWsConnectLogic(context.Background(), &svc.ServiceContext{AccountRpc: client})
		if data, err := l.SendChatMessage(15, &types.SendMessageRequest{InquiryID: 8, Content: "咨询"}); err == nil || len(data) != 0 {
			t.Fatal("invalid RPC result accepted")
		}
	}
}
func TestInquiryTargets(t *testing.T) {
	for _, r := range []types.SendMessageRequest{{InquiryID: 1, InquiryAccountID: 2}, {InquiryID: 1, ToUserID: 2}, {InquiryAccountID: 3, GroupID: 4}, {InquiryID: -1}, {InquiryAccountID: -1}} {
		r.Content = "消息"
		if ValidateSendMessage(3, &r) == nil {
			t.Fatal("invalid target", r)
		}
	}
}
