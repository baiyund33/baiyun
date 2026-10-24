package handler

import (
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/rpc/socialclient"
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http/httptest"
	"strings"
	"testing"
)

type createGroupRPCStub struct {
	socialclient.Social
	actor int64
	err   error
}

func (s *createGroupRPCStub) CreateGroup(_ context.Context, in *socialclient.CreateGroupRequest, _ ...grpc.CallOption) (*socialclient.CreateGroupResponse, error) {
	s.actor = in.UserId
	return &socialclient.CreateGroupResponse{Group: &socialclient.GroupInfo{Id: 9, Name: in.Name, OwnerUserId: in.UserId}}, s.err
}
func TestGroupHTTPUsesJWTContextRatherThanBodyIdentity(t *testing.T) {
	rpc := &createGroupRPCStub{}
	handler := createGroupHandler(&svc.ServiceContext{SocialRpc: rpc})
	request := httptest.NewRequest("POST", "/api/social/groups", strings.NewReader(`{"name":"test","userId":999,"memberIds":[]}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(request.Context(), "userId", "16"))
	response := httptest.NewRecorder()
	handler(response, request)
	if response.Code != 200 || rpc.actor != 16 {
		t.Fatalf("wrong actor/status %d %d %s", rpc.actor, response.Code, response.Body.String())
	}
	rpc.err = status.Error(codes.PermissionDenied, "只有群主可以操作")
	response = httptest.NewRecorder()
	request = httptest.NewRequest("POST", "/api/social/groups", strings.NewReader(`{"name":"test"}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(request.Context(), "userId", "16"))
	handler(response, request)
	if response.Code != 403 {
		t.Fatalf("wrong error response: %d %s", response.Code, response.Body.String())
	}
}
func TestGroupHTTPRequiresAuthenticatedContext(t *testing.T) {
	handler := createGroupHandler(&svc.ServiceContext{})
	request := httptest.NewRequest("POST", "/api/social/groups", strings.NewReader(`{"name":"test"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler(response, request)
	if response.Code != 401 {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
}

func TestGroupHTTPMalformedJSONReturnsJSON400(t *testing.T) {
	handler := createGroupHandler(&svc.ServiceContext{})
	request := httptest.NewRequest("POST", "/api/social/groups", strings.NewReader(`{"name":`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler(response, request)
	if response.Code != 400 || !strings.Contains(response.Body.String(), `"message"`) {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
}
