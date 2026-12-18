package logic

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/rpc/account"
)

func TestInquiryRPCRejectsInvalidRequests(t *testing.T) {
	send := NewSendInquiryLogic(context.Background(), nil)
	for _, req := range []*account.InquirySend{
		{ActorId: 1, AccountId: 1, ThreadId: 2, Content: "hello"},
		{ActorId: 1, ThreadId: 1, Content: "  "},
		{ActorId: 1, ThreadId: 1, Content: "hello\x00"},
		{ActorId: 1, AccountId: 1, Content: strings.Repeat("字", 1001)},
		{AccountId: 2, Content: "hello"},
	} {
		if _, err := send.SendInquiry(req); status.Code(err) != codes.InvalidArgument {
			t.Fatal("accepted invalid send")
		}
	}
	history := NewInquiryHistoryLogic(context.Background(), nil)
	for _, q := range []*account.InquiryQuery{{ActorId: 1}, {ThreadId: 2}, {ActorId: 1, AccountId: 1, ThreadId: 2}, {ActorId: 1, ThreadId: 1, Before: -1}} {
		if _, err := history.InquiryHistory(q); status.Code(err) != codes.InvalidArgument {
			t.Fatal("accepted invalid query")
		}
	}
}
