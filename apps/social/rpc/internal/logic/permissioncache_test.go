package logic

import (
	"context"
	"errors"
	"testing"

	"baiyun/apps/social/rpc/internal/permissioncache"
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type permissionFriendModel struct {
	friendModelStub
	queries     int
	afterDelete func()
}

func (m *permissionFriendModel) AreMutualFriends(ctx context.Context, id int64, ids []int64) (bool, error) {
	m.queries++
	return m.friendModelStub.AreMutualFriends(ctx, id, ids)
}
func (m *permissionFriendModel) DeleteByUserID(ctx context.Context, id, friend int64) (bool, error) {
	deleted, err := m.friendModelStub.DeleteByUserID(ctx, id, friend)
	if err == nil && m.afterDelete != nil {
		m.afterDelete()
	}
	return deleted, err
}
func (m *permissionFriendModel) CreatePair(ctx context.Context, session sqlx.Session, a, b int64) error {
	if _, err := session.ExecCtx(ctx, "insert permission pair"); err != nil {
		return err
	}
	m.relations[[2]int64{a, b}], m.relations[[2]int64{b, a}] = true, true
	return nil
}

func permissionServices(t *testing.T, mutual bool) (*svc.ServiceContext, *permissionFriendModel, *miniredis.Miniredis) {
	t.Helper()
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	s := miniredis.RunT(t)
	if err := s.Server().Register("CONFIG", func(peer *server.Peer, _ string, _ []string) {
		peer.WriteLen(2)
		peer.WriteBulk("maxmemory-policy")
		peer.WriteBulk("noeviction")
	}); err != nil {
		t.Fatal(err)
	}
	c, err := permissioncache.New(permissioncache.Config{Enabled: true, Host: s.Addr(), TTLSeconds: 30, TimeoutMs: 100})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	m := &permissionFriendModel{friendModelStub: friendModelStub{relations: map[[2]int64]bool{{16, 17}: mutual, {17, 16}: mutual}}}
	return &svc.ServiceContext{FriendModel: m, PermissionCache: c}, m, s
}

func permissionAllowed(t *testing.T, services *svc.ServiceContext, a, b int64) bool {
	t.Helper()
	r, err := NewCheckChatPermissionLogic(context.Background(), services).CheckChatPermission(&social.CheckChatPermissionRequest{FromUserId: a, ToUserId: b})
	if err != nil {
		t.Fatal(err)
	}
	return r.Allowed
}

func TestPermissionCacheDeleteEitherDirectionInvalidatesAuthorization(t *testing.T) {
	for _, direction := range [][2]int64{{16, 17}, {17, 16}} {
		t.Run(map[int64]string{16: "forward", 17: "reverse"}[direction[0]], func(t *testing.T) {
			services, m, _ := permissionServices(t, true)
			if !permissionAllowed(t, services, 16, 17) || !permissionAllowed(t, services, 17, 16) || m.queries != 1 {
				t.Fatal("permission hit did not reuse canonical pair")
			}
			_, err := NewDeleteFriendLogic(context.Background(), services).DeleteFriend(&social.DeleteFriendRequest{UserId: direction[0], FriendUserId: direction[1]})
			if err != nil {
				t.Fatal(err)
			}
			if permissionAllowed(t, services, 16, 17) || permissionAllowed(t, services, 17, 16) {
				t.Fatal("one-way deletion retained either direction's permission")
			}
			if m.queries != 2 {
				t.Fatalf("cache not refreshed once: %d", m.queries)
			}
		})
	}
}

func TestPermissionCacheAcceptClearsNegativeAfterCommitAndRejectDoesNotMutate(t *testing.T) {
	for _, desired := range []int32{1, 2} {
		t.Run(map[int32]string{1: "accept", 2: "reject"}[desired], func(t *testing.T) {
			services, m, _ := permissionServices(t, false)
			if permissionAllowed(t, services, 16, 17) {
				t.Fatal("missing relation allowed")
			}
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec("update request").WithArgs(int64(desired)).WillReturnResult(sqlmock.NewResult(0, 1))
			if desired == 1 {
				mock.ExpectExec("insert permission pair").WillReturnResult(sqlmock.NewResult(0, 2))
			}
			mock.ExpectCommit()
			services.MysqlConn = sqlx.NewSqlConnFromDB(db)
			services.FriendRequestModel = cacheRequestModel{}
			_, err = NewHandleFriendApplicationLogic(context.Background(), services).HandleFriendApplication(&social.HandleFriendApplicationRequest{Id: 9, UserId: 17, Status: desired})
			if err != nil {
				t.Fatal(err)
			}
			if permissionAllowed(t, services, 17, 16) != (desired == 1) {
				t.Fatal("permission not refreshed after commit")
			}
			want := 1
			if desired == 1 {
				want = 2
			}
			if m.queries != want {
				t.Fatalf("unexpected query count %d want %d", m.queries, want)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPermissionCacheUnavailableFencePreventsRelationshipWrites(t *testing.T) {
	services, m, s := permissionServices(t, true)
	s.SetError("redis unavailable")
	_, err := NewDeleteFriendLogic(context.Background(), services).DeleteFriend(&social.DeleteFriendRequest{UserId: 16, FriendUserId: 17})
	if status.Code(err) != codes.Unavailable || m.deleteCalls != 0 {
		t.Fatalf("unfenced delete: %v calls=%d", err, m.deleteCalls)
	}
	services.FriendRequestModel = cacheRequestModel{} // nil MysqlConn must never be reached
	_, err = NewHandleFriendApplicationLogic(context.Background(), services).HandleFriendApplication(&social.HandleFriendApplicationRequest{Id: 9, UserId: 17, Status: 1})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("unfenced accept: %v", err)
	}
	if !permissionAllowed(t, services, 16, 17) {
		t.Fatal("Redis outage did not use authoritative relation")
	}
}

func TestPermissionCacheCompletionFailureDoesNotUndoDeleteAndOtherClientBypasses(t *testing.T) {
	services, m, s := permissionServices(t, true)
	if !permissionAllowed(t, services, 16, 17) {
		t.Fatal("missing initial allow")
	}
	m.afterDelete = func() { s.SetError("post-commit cache failure") }
	_, err := NewDeleteFriendLogic(context.Background(), services).DeleteFriend(&social.DeleteFriendRequest{UserId: 16, FriendUserId: 17})
	if err != nil {
		t.Fatalf("confirmed delete changed into failure: %v", err)
	}
	s.SetError("")
	reader, err := permissioncache.New(permissioncache.Config{Enabled: true, Host: s.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	services.PermissionCache = reader
	for i := 0; i < 2; i++ {
		if permissionAllowed(t, services, 17, 16) {
			t.Fatal("another client used stale allow after failed completion")
		}
	}
	if reader.Stats().DirtyLookups != 2 {
		t.Fatal("persistent dirty fence not observed across clients")
	}
}

func TestPermissionCacheDatabaseErrorKeepsFence(t *testing.T) {
	services, m, _ := permissionServices(t, true)
	_ = permissionAllowed(t, services, 16, 17)
	m.deleteErr = errors.New("commit result unknown")
	_, err := NewDeleteFriendLogic(context.Background(), services).DeleteFriend(&social.DeleteFriendRequest{UserId: 16, FriendUserId: 17})
	if status.Code(err) != codes.Internal {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if !permissionAllowed(t, services, 16, 17) {
			t.Fatal("DB fallback changed permission result")
		}
	}
	if services.PermissionCache.Stats().DirtyLookups != 2 {
		t.Fatal("uncertain write fence removed")
	}
}

func TestPermissionCacheTransactionFailureLeavesPairUncached(t *testing.T) {
	for _, failCommit := range []bool{false, true} {
		t.Run(map[bool]string{false: "rollback", true: "commit unknown"}[failCommit], func(t *testing.T) {
			services, _, _ := permissionServices(t, false)
			_ = permissionAllowed(t, services, 16, 17)
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec("update request").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
			if failCommit {
				mock.ExpectExec("insert permission pair").WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectCommit().WillReturnError(errors.New("commit unknown"))
			} else {
				mock.ExpectExec("insert permission pair").WillReturnError(errors.New("write failed"))
				mock.ExpectRollback()
			}
			services.MysqlConn = sqlx.NewSqlConnFromDB(db)
			services.FriendRequestModel = cacheRequestModel{}
			_, err = NewHandleFriendApplicationLogic(context.Background(), services).HandleFriendApplication(&social.HandleFriendApplicationRequest{Id: 9, UserId: 17, Status: 1})
			if err == nil {
				t.Fatal("failed transaction reported success")
			}
			_ = permissionAllowed(t, services, 16, 17)
			if services.PermissionCache.Stats().DirtyLookups != 1 {
				t.Fatal("uncertain transaction reenabled cache")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
