package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/social/rpc/social"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc"
)

func friendCache(t *testing.T) (*readcache.Cache, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
	t.Setenv("BAIYUN_READ_CACHE_HOST", server.Addr())
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	c, err := readcache.New(readcache.Config{TTLSeconds: 30, TimeoutMs: 50})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, server
}

type listCacheModel struct {
	friendModelStub
	counts, finds int
}

func (m *listCacheModel) CountByUserID(_ context.Context, id int64) (int64, error) {
	m.counts++
	var count int64
	for pair, v := range m.relations {
		if pair[0] == id && v {
			count++
		}
	}
	return count, nil
}
func (m *listCacheModel) FindByUserID(_ context.Context, id, limit, offset int64) ([]*models.Friend, error) {
	m.finds++
	rows := []*models.Friend{}
	if offset > 0 {
		return rows, nil
	}
	for pair, v := range m.relations {
		if pair[0] == id && v {
			rows = append(rows, &models.Friend{Id: 1, UserId: id, FriendUserId: pair[1], CreatedAt: time.Unix(100, 0)})
		}
	}
	return rows, nil
}

func (m *listCacheModel) FindFollowerIDsAfter(_ context.Context, friendUserID, afterUserID, limit int64) ([]int64, error) {
	ids := make([]int64, 0)
	for pair, v := range m.relations {
		if pair[1] == friendUserID && v && pair[0] > afterUserID {
			ids = append(ids, pair[0])
		}
	}
	// 简单排序满足严格递增约定。
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	if int64(len(ids)) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

type cacheNames struct {
	userclient.User
	name  string
	calls int
}

func (u *cacheNames) GetUsers(_ context.Context, in *userclient.GetUsersRequest, _ ...grpc.CallOption) (*userclient.GetUsersResponse, error) {
	u.calls++
	r := &userclient.GetUsersResponse{}
	for _, id := range in.Ids {
		r.Users = append(r.Users, &userclient.UserInfo{Id: id, Name: u.name})
	}
	return r, nil
}

func TestFriendListHitDeleteAndNicknameInvalidation(t *testing.T) {
	c, _ := friendCache(t)
	ctx := context.Background()
	model := &listCacheModel{friendModelStub: friendModelStub{relations: map[[2]int64]bool{{16, 17}: true, {17, 16}: true}}}
	names := &cacheNames{name: "old"}
	services := &svc.ServiceContext{FriendModel: model, UserRpc: names, ReadCache: c}
	list := func(id int64) *social.ListFriendsResponse {
		t.Helper()
		r, err := NewListFriendsLogic(ctx, services).ListFriends(&social.ListFriendsRequest{UserId: id})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if list(16).List[0].Name != "old" {
		t.Fatal("missing name")
	}
	_ = list(16)
	if model.counts != 1 || model.finds != 1 || names.calls != 1 {
		t.Fatal("hit reached SQL/RPC")
	}
	_ = list(17)
	names.name = "new"
	c.Invalidate(ctx, readcache.Profiles)
	if list(16).List[0].Name != "new" {
		t.Fatal("stale nickname")
	}
	_ = list(17)
	_, err := NewDeleteFriendLogic(ctx, services).DeleteFriend(&social.DeleteFriendRequest{UserId: 16, FriendUserId: 17})
	if err != nil {
		t.Fatal(err)
	}
	if r := list(16); r.Total != 0 || len(r.List) != 0 {
		t.Fatal("deleted friend still cached")
	}
	before := model.counts
	if list(17).Total != 1 || model.counts != before {
		t.Fatal("one-way deletion invalidated reverse relation")
	}
}

type cacheRequestModel struct{ models.FriendRequestModel }

func (cacheRequestModel) FindOne(context.Context, int64) (*models.FriendRequest, error) {
	return &models.FriendRequest{Id: 9, FromUserId: 16, ToUserId: 17, Status: 0}, nil
}
func (cacheRequestModel) UpdatePendingStatus(ctx context.Context, session sqlx.Session, id, userID, desired int64) (bool, error) {
	_, err := session.ExecCtx(ctx, "update request set status=?", desired)
	return err == nil, err
}

type cachePairModel struct{ models.FriendModel }

func (cachePairModel) CreatePair(ctx context.Context, session sqlx.Session, _, _ int64) error {
	_, err := session.ExecCtx(ctx, "insert pair")
	return err
}

func TestAcceptInvalidatesBothOnlyAfterCommit(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[rollback], func(t *testing.T) {
			c, _ := friendCache(t)
			ctx := context.Background()
			calls := map[int64]int{}
			load := func(id int64) {
				t.Helper()
				_, err := readcache.Load(c, ctx, []string{readcache.Friends(id), readcache.Profiles}, "accept:"+readcache.Friends(id), func(context.Context) (*social.ListFriendsResponse, error) {
					calls[id]++
					return &social.ListFriendsResponse{}, nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			load(16)
			load(17)
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec("update request").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
			if rollback {
				mock.ExpectExec("insert pair").WillReturnError(errors.New("db failed"))
				mock.ExpectRollback()
			} else {
				mock.ExpectExec("insert pair").WillReturnResult(sqlmock.NewResult(1, 2))
				mock.ExpectCommit()
			}
			services := &svc.ServiceContext{SQLConn: sqlx.NewSqlConnFromDB(db), FriendRequestModel: cacheRequestModel{}, FriendModel: cachePairModel{}, ReadCache: c}
			_, err = NewHandleFriendApplicationLogic(ctx, services).HandleFriendApplication(&social.HandleFriendApplicationRequest{Id: 9, UserId: 17, Status: 1})
			if rollback != (err != nil) {
				t.Fatal("wrong transaction result", err)
			}
			load(16)
			load(17)
			want := 2
			if rollback {
				want = 1
			}
			if calls[16] != want || calls[17] != want {
				t.Fatal("invalidated before commit or missed invalidation", calls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTargetedProfileEventsDoNotInvalidateUnrelatedUsers(t *testing.T) {
	c, _ := friendCache(t)
	ctx := context.Background()
	// 16 加了 17 为好友；99 加了 100 为好友（99 与 17 完全无关）。
	model := &listCacheModel{friendModelStub: friendModelStub{relations: map[[2]int64]bool{
		{16, 17}:  true,
		{17, 16}:  true,
		{99, 100}: true,
		{100, 99}: true,
	}}}
	names := &cacheNames{name: "old"}
	services := &svc.ServiceContext{
		FriendModel:          model,
		UserRpc:              names,
		ReadCache:            c,
		ProfileEventsEnabled: true,
	}
	list := func(id int64) *social.ListFriendsResponse {
		t.Helper()
		r, err := NewListFriendsLogic(ctx, services).ListFriends(&social.ListFriendsRequest{UserId: id})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	if list(16).List[0].Name != "old" || list(99).List[0].Name != "old" {
		t.Fatal("initial cache fill failed")
	}
	countsAfterWarm := model.counts
	// 开启定向事件模式后，全局 Profiles 失效不应波及好友列表。
	c.Invalidate(ctx, readcache.Profiles)
	_ = list(16)
	_ = list(99)
	if model.counts != countsAfterWarm {
		t.Fatal("global Profiles invalidation should not affect targeted profile-event mode")
	}

	// 用户 17 改名，消费定向失效事件：只失效 16 的缓存，陌生人 99 必须继续命中！
	names.name = "new"
	consumer, err := profileevent.NewConsumer(profileevent.ConsumerConfig{
		Enabled:             true,
		Brokers:             []string{"127.0.0.1:9092"},
		QueryBatchSize:      10,
		InvalidateBatchSize: 10,
	}, model, c)
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	event, _ := profileevent.NewEvent(profileevent.TypeUpdated, 17)
	if invalidated, err := consumer.HandleEvent(ctx, event); err != nil || invalidated != 1 {
		t.Fatalf("expected 1 follower invalidated, got (%d, %v)", invalidated, err)
	}

	if got := list(16).List[0].Name; got != "new" {
		t.Fatalf("follower 16 got stale nickname %q", got)
	}
	countsAfterFollowerReload := model.counts
	if got := list(99).List[0].Name; got != "old" || model.counts != countsAfterFollowerReload {
		t.Fatalf("unrelated user 99 cache was invalidated (name=%q, counts=%d vs %d)", got, model.counts, countsAfterFollowerReload)
	}
}
