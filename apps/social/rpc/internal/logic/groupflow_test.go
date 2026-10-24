package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/social/rpc/social"
	"baiyun/apps/user/rpc/userclient"
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"
	"testing"
	"time"
)

type groupStoreStub struct {
	models.GroupStore
	created []int64
	group   *models.ChatGroup
	members []*models.GroupMember
	err     error
	list    []*models.ChatGroup
	invited bool
}

func (m *groupStoreStub) Create(_ context.Context, owner int64, name string, ids []int64) (*models.ChatGroup, error) {
	m.created = append([]int64{}, ids...)
	return &models.ChatGroup{Id: 9, OwnerUserId: owner, Name: name, CreatedAt: time.Now()}, m.err
}
func (m *groupStoreStub) Members(context.Context, int64, int64) (*models.ChatGroup, []*models.GroupMember, error) {
	return m.group, m.members, m.err
}
func (m *groupStoreStub) List(context.Context, int64, int64, int64) ([]*models.ChatGroup, error) {
	return m.list, m.err
}
func (m *groupStoreStub) Invite(context.Context, int64, int64, []int64) error {
	m.invited = true
	return m.err
}

type groupUsersStub struct {
	userclient.User
	missing bool
}

func (m *friendModelStub) AreMutualFriends(_ context.Context, userID int64, ids []int64) (bool, error) {
	for _, id := range ids {
		if !m.relations[[2]int64{userID, id}] || !m.relations[[2]int64{id, userID}] {
			return false, nil
		}
	}
	return true, nil
}

func (m *groupUsersStub) GetUsers(_ context.Context, in *userclient.GetUsersRequest, _ ...grpc.CallOption) (*userclient.GetUsersResponse, error) {
	result := &userclient.GetUsersResponse{}
	if !m.missing {
		for _, id := range in.Ids {
			result.Users = append(result.Users, &userclient.UserInfo{Id: id, Name: "test"})
		}
	}
	return result, nil
}
func TestGroupCreateValidatesNameAndIDsBeforeStorage(t *testing.T) {
	s := &svc.ServiceContext{}
	l := NewCreateGroupLogic(context.Background(), s)
	for _, req := range []*social.CreateGroupRequest{{UserId: 16, Name: " "}, {UserId: 16, Name: strings.Repeat("群", 65)}, {Name: "test"}, {UserId: 16, Name: "test", MemberIds: []int64{16}}} {
		if _, err := l.CreateGroup(req); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
}
func TestGroupCreateChecksMutualFriendsAndDeduplicates(t *testing.T) {
	store := &groupStoreStub{}
	friends := &friendModelStub{relations: map[[2]int64]bool{{16, 17}: true, {17, 16}: true}}
	s := &svc.ServiceContext{Groups: store, FriendModel: friends, UserRpc: &groupUsersStub{}}
	result, err := NewCreateGroupLogic(context.Background(), s).CreateGroup(&social.CreateGroupRequest{UserId: 16, Name: " 学习群 ", MemberIds: []int64{17, 17}})
	if err != nil || result.Group.Name != "学习群" || len(store.created) != 1 {
		t.Fatalf("%v %v", result, err)
	}
	delete(friends.relations, [2]int64{17, 16})
	store.created = nil
	if _, err = NewCreateGroupLogic(context.Background(), s).CreateGroup(&social.CreateGroupRequest{UserId: 16, Name: "test", MemberIds: []int64{17}}); status.Code(err) != codes.PermissionDenied || store.created != nil {
		t.Fatal(err)
	}
}
func TestGroupCreateRejectsMissingUser(t *testing.T) {
	s := &svc.ServiceContext{UserRpc: &groupUsersStub{missing: true}}
	_, err := NewCreateGroupLogic(context.Background(), s).CreateGroup(&social.CreateGroupRequest{UserId: 16, Name: "test"})
	if status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
}
func TestGroupRecipientsDoesNotRequireNicknameService(t *testing.T) {
	store := &groupStoreStub{group: &models.ChatGroup{Id: 9}, members: []*models.GroupMember{{UserId: 16}, {UserId: 17}}}
	l := NewGetGroupRecipientsLogic(context.Background(), &svc.ServiceContext{Groups: store})
	result, err := l.GetGroupRecipients(&social.GroupActorRequest{UserId: 16, GroupId: 9})
	if err != nil || len(result.UserIds) != 2 {
		t.Fatal(err)
	}
	store.err = models.ErrGroupDenied
	if _, err = l.GetGroupRecipients(&social.GroupActorRequest{UserId: 18, GroupId: 9}); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
}
func TestGroupInviteRejectsNonOwnerBeforeExternalLookups(t *testing.T) {
	store := &groupStoreStub{group: &models.ChatGroup{Id: 9, OwnerUserId: 16}}
	_, err := NewInviteGroupMembersLogic(context.Background(), &svc.ServiceContext{Groups: store}).InviteGroupMembers(&social.InviteGroupMembersRequest{UserId: 17, GroupId: 9, MemberIds: []int64{18}})
	if status.Code(err) != codes.PermissionDenied || store.invited {
		t.Fatal(err)
	}
}
func TestGroupListCursorAfterTrimming(t *testing.T) {
	store := &groupStoreStub{list: []*models.ChatGroup{{Id: 9}, {Id: 8}, {Id: 7}}}
	result, err := NewListGroupsLogic(context.Background(), &svc.ServiceContext{Groups: store}).ListGroups(&social.ListGroupsRequest{UserId: 16, Limit: 2})
	if err != nil || len(result.List) != 2 || !result.HasMore || result.NextCursor != 8 {
		t.Fatalf("%v %v", result, err)
	}
}
