package logic

import (
	model "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"
	"baiyun/apps/im/ws/internal/svc"
	"baiyun/apps/im/ws/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"context"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type groupSocialStub struct {
	socialclient.Social
	ids []int64
	err error
}

func (s *groupSocialStub) GetGroupRecipients(_ context.Context, in *socialclient.GroupActorRequest, _ ...grpc.CallOption) (*socialclient.GetGroupRecipientsResponse, error) {
	if in.UserId != 16 || in.GroupId != 9 {
		return nil, status.Error(codes.PermissionDenied, "not member")
	}
	return &socialclient.GetGroupRecipientsResponse{UserIds: s.ids}, s.err
}

type groupMongoStub struct {
	model.ChatLogModel
	record *model.ChatLog
	err    error
}

func (s *groupMongoStub) Insert(_ context.Context, record *model.ChatLog) error {
	if s.err != nil {
		return s.err
	}
	record.ID = bson.NewObjectID()
	s.record = record
	return nil
}
func groupLogic(social *groupSocialStub, store *groupMongoStub, manager *connection.Manager) *WsConnectLogic {
	return NewWsConnectLogic(context.Background(), &svc.ServiceContext{SocialRpc: social, ChatLogModel: store, Connections: manager})
}
func TestGroupMessageSavesOneRecordAndPushesAllRecipientConnections(t *testing.T) {
	manager := connection.NewManager()
	done := make(chan struct{})
	ready := make(chan struct{}, 3)
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		client := connection.NewClient(conn)
		manager.Add(id, client)
		defer manager.Remove(id, client)
		ready <- struct{}{}
		<-done
	}))
	defer server.Close()
	defer once.Do(func() { close(done) })
	clients := make([]*websocket.Conn, 0, 3)
	for _, id := range []string{"17", "17", "18"} {
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?id="+id, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		clients = append(clients, conn)
		<-ready
	}
	store := &groupMongoStub{}
	l := groupLogic(&groupSocialStub{ids: []int64{16, 17, 18}}, store, manager)
	data, err := l.SendChatMessage(16, &types.SendMessageRequest{GroupID: 9, Content: "群消息"})
	if err != nil {
		t.Fatal(err)
	}
	var ack types.ChatMessage
	if err = json.Unmarshal(data, &ack); err != nil || ack.Delivery != "forwarded" || ack.GroupID != 9 {
		t.Fatalf("%s %v", data, err)
	}
	if store.record.ConversationID != "group_9" || store.record.ToUserID != 0 {
		t.Fatal("mixed private conversation")
	}
	for _, client := range clients {
		client.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, message, err := client.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var received types.ChatMessage
		if err = json.Unmarshal(message, &received); err != nil || received.ID != ack.ID || received.Type != "group_chat" || received.GroupID != 9 {
			t.Fatalf("%s %v", message, err)
		}
	}
}
func TestGroupMessageOfflineStoredAndMongoFailure(t *testing.T) {
	store := &groupMongoStub{}
	l := groupLogic(&groupSocialStub{ids: []int64{16, 17}}, store, connection.NewManager())
	data, err := l.SendChatMessage(16, &types.SendMessageRequest{GroupID: 9, Content: "offline"})
	if err != nil {
		t.Fatal(err)
	}
	var result types.ChatMessage
	json.Unmarshal(data, &result)
	if result.Delivery != "stored" || store.record == nil {
		t.Fatal(string(data))
	}
	store.err = errors.New("mongo failed")
	if _, err = l.SendChatMessage(16, &types.SendMessageRequest{GroupID: 9, Content: "fail"}); err == nil {
		t.Fatal("must not report success")
	}
}
func TestGroupMessageRejectsNonMemberBeforeSave(t *testing.T) {
	for _, social := range []*groupSocialStub{{err: status.Error(codes.PermissionDenied, "denied")}, {ids: []int64{17, 18}}} {
		store := &groupMongoStub{}
		l := groupLogic(social, store, connection.NewManager())
		if _, err := l.SendChatMessage(16, &types.SendMessageRequest{GroupID: 9, Content: "no"}); err == nil || store.record != nil {
			t.Fatal("unauthorized message saved")
		}
	}
}
func TestGroupMessageRejectsAmbiguousTargets(t *testing.T) {
	for _, req := range []*types.SendMessageRequest{{GroupID: 9, ToUserID: 17, Content: "bad"}, {GroupID: -1, Content: "bad"}, {GroupID: 9, Content: " "}} {
		if err := ValidateSendMessage(16, req); err == nil {
			t.Fatal("accepted invalid group message")
		}
	}
}
