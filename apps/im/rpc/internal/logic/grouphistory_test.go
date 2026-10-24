package logic

import (
	model "baiyun/apps/im/models"
	"baiyun/apps/im/rpc/im"
	"baiyun/apps/im/rpc/internal/svc"
	"baiyun/apps/social/rpc/socialclient"
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

type historySocialStub struct {
	socialclient.Social
	err error
}

func (s *historySocialStub) GetGroupRecipients(context.Context, *socialclient.GroupActorRequest, ...grpc.CallOption) (*socialclient.GetGroupRecipientsResponse, error) {
	return &socialclient.GetGroupRecipientsResponse{UserIds: []int64{16, 17}}, s.err
}

type groupHistoryStore struct {
	model.ChatLogModel
	called  bool
	records []*model.ChatLog
	t       *testing.T
}

func (s *groupHistoryStore) ListByConversation(_ context.Context, id, before string, limit int64) ([]*model.ChatLog, error) {
	s.called = true
	if id != "group_9" || before != "" || limit != 3 {
		s.t.Fatalf("wrong query %s %s %d", id, before, limit)
	}
	return s.records, nil
}
func TestGroupHistoryRejectsOutsiderBeforeMongo(t *testing.T) {
	store := &groupHistoryStore{t: t}
	l := NewListGroupHistoryLogic(context.Background(), &svc.ServiceContext{ChatLogModel: store, SocialRpc: &historySocialStub{err: status.Error(codes.PermissionDenied, "not member")}})
	if _, err := l.ListGroupHistory(&im.ListGroupHistoryRequest{UserId: 18, GroupId: 9, Limit: 2}); status.Code(err) != codes.PermissionDenied || store.called {
		t.Fatal(err)
	}
}
func TestGroupHistoryHasSeparateConversationAndCursor(t *testing.T) {
	store := &groupHistoryStore{t: t, records: []*model.ChatLog{{ID: bson.NewObjectID(), GroupID: 9, FromUserID: 16}, {ID: bson.NewObjectID(), GroupID: 9, FromUserID: 17}, {ID: bson.NewObjectID(), GroupID: 9, FromUserID: 16}}}
	l := NewListGroupHistoryLogic(context.Background(), &svc.ServiceContext{ChatLogModel: store, SocialRpc: &historySocialStub{}})
	result, err := l.ListGroupHistory(&im.ListGroupHistoryRequest{UserId: 16, GroupId: 9, Limit: 2})
	if err != nil || !result.HasMore || len(result.List) != 2 || result.NextCursor != store.records[1].ID.Hex() || result.List[0].GroupId != 9 {
		t.Fatalf("%v %v", result, err)
	}
}
func TestGroupHistoryRejectsInvalidInputs(t *testing.T) {
	l := NewListGroupHistoryLogic(context.Background(), &svc.ServiceContext{})
	for _, in := range []*im.ListGroupHistoryRequest{{UserId: 16}, {UserId: 16, GroupId: 9, BeforeId: "bad"}, {UserId: 16, GroupId: 9, Limit: 51}} {
		if _, err := l.ListGroupHistory(in); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
}
