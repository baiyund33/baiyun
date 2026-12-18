package models

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"baiyun/internal/pgtest"
	"baiyun/pkg/pgstore"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestPostgresSocialTransactions(t *testing.T) {
	conn := pgtest.Database(t, "friend.sql", "friend_request.sql", "chat_group.sql", "group_member.sql")
	ctx := context.Background()
	friends := NewFriendModel(conn)
	requests := NewFriendRequestModel(conn)
	requestID, err := requests.Insert(ctx, &FriendRequest{FromUserId: 16, ToUserId: 17, Message: "你好"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = requests.Insert(ctx, &FriendRequest{FromUserId: 16, ToUserId: 17}); !pgstore.IsUniqueViolation(err) {
		t.Fatalf("duplicate request: %v", err)
	}
	err = conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
		changed, err := requests.UpdatePendingStatus(ctx, s, requestID, 17, 1)
		if err != nil {
			return err
		}
		if !changed {
			return errors.New("not updated")
		}
		if err = friends.CreatePair(ctx, s, 17, 16); err != nil {
			return err
		}
		return friends.CreatePair(ctx, s, 16, 17) // 重复创建关系不破坏当前事务。
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := friends.AreMutualFriends(ctx, 16, []int64{17}); err != nil || !ok {
		t.Fatalf("mutual: %v", err)
	}
	if ok, err := friends.AreMutualFriends(ctx, 16, []int64{17, 18}); err != nil || ok {
		t.Fatalf("partial: %v", err)
	}
	if ids, err := friends.FindFollowerIDsAfter(ctx, 17, 0, 200); err != nil || len(ids) != 1 || ids[0] != 16 {
		t.Fatalf("followers: %v %v", ids, err)
	}
	if rows, err := friends.FindByUserID(ctx, 16, 20, 0); err != nil || len(rows) != 1 {
		t.Fatalf("friends: %v", err)
	}
	if n, err := friends.CountByUserID(ctx, 16); err != nil || n != 1 {
		t.Fatalf("count: %v", err)
	}
	if rows, err := requests.FindReceived(ctx, 17, 20, 0); err != nil || len(rows) != 1 {
		t.Fatalf("requests: %v", err)
	}
	if n, err := requests.CountReceived(ctx, 17); err != nil || n != 1 {
		t.Fatalf("requests count: %v", err)
	}
	before, err := requests.FindOne(ctx, requestID)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if ok, err := requests.Reopen(ctx, requestID, 1, "重新申请"); err != nil || !ok {
		t.Fatalf("reopen: %v", err)
	}
	after, err := requests.FindOne(ctx, requestID)
	if err != nil || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("timestamp: %v", err)
	}
	if ok, err := requests.Reopen(ctx, requestID, 1, "过时更新"); err != nil || ok {
		t.Fatalf("stale update: %v", err)
	}
	if _, err = friends.DeleteByUserID(ctx, 16, 17); err != nil {
		t.Fatal(err)
	}
	if ok, err := friends.AreMutualFriends(ctx, 17, []int64{16}); err != nil || ok {
		t.Fatalf("one-way permission: %v", err)
	}
	store := NewGroupStore(conn)
	group, err := store.Create(ctx, 16, "测试群", []int64{17})
	if err != nil {
		t.Fatal(err)
	}
	if groups, err := store.List(ctx, 16, 0, 20); err != nil || len(groups) != 1 {
		t.Fatalf("groups: %v", err)
	}
	if groups, err := store.List(ctx, 16, group.Id, 20); err != nil || len(groups) != 0 {
		t.Fatalf("cursor: %v", err)
	}
	if err = store.Invite(ctx, 16, group.Id, []int64{18}); err != nil {
		t.Fatal(err)
	}
	if err = store.Leave(ctx, 18, group.Id); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.Members(ctx, 18, group.Id); !errors.Is(err, ErrGroupDenied) {
		t.Fatalf("outsider: %v", err)
	}
	// 两次并发邀请必须通过同一群行锁串行检查容量。
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, start := range []int64{200, 300} {
		ids := make([]int64, 50)
		for i := range ids {
			ids[i] = start + int64(i)
		}
		wg.Add(1)
		go func() { defer wg.Done(); results <- store.Invite(ctx, 16, group.Id, ids) }()
	}
	wg.Wait()
	close(results)
	success, full := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrGroupFull) {
			full++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || full != 1 {
		t.Fatalf("capacity race: success=%d full=%d", success, full)
	}
	// 在写群之后触发成员唯一冲突，整次创建必须回滚。
	if _, err = store.Create(ctx, 16, "应回滚", []int64{17, 17}); err == nil {
		t.Fatal("duplicate member accepted")
	}
	var count int64
	if err = conn.QueryRowCtx(ctx, &count, "select count(*) from chat_group where name=$1", "应回滚"); err != nil || count != 0 {
		t.Fatalf("rollback: %d %v", count, err)
	}
	if err = store.Dissolve(ctx, 16, group.Id); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.Members(ctx, 16, group.Id); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("dissolved: %v", err)
	}
	pgtest.ExecFile(t, conn, "../../../../deploy/postgresql/reset-social-sequences.sql")
}
