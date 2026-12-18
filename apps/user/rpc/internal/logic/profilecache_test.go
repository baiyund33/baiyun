package logic

import (
	"context"
	"errors"
	"testing"

	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/models"
	"baiyun/apps/user/rpc/user"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"
	"github.com/alicebob/miniredis/v2"
)

type profileModel struct {
	models.UserModel
	name     string
	writeErr error
}

func (m *profileModel) FindOne(context.Context, int64) (*models.User, error) {
	return &models.User{Id: 17, Name: m.name}, nil
}
func (m *profileModel) UpdateFields(_ context.Context, _ int64, name, phone string) error {
	if m.writeErr != nil {
		return m.writeErr
	}
	if name != "" {
		m.name = name
	}
	return nil
}
func (m *profileModel) Delete(context.Context, int64) error { return m.writeErr }

func TestProfileWritesInvalidateFriendPageEpochAfterSuccess(t *testing.T) {
	for _, action := range []string{"rename", "phone-only", "delete", "failed-rename", "failed-delete"} {
		t.Run(action, func(t *testing.T) {
			server := miniredis.RunT(t)
			t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
			t.Setenv("BAIYUN_READ_CACHE_HOST", server.Addr())
			t.Setenv("BAIYUN_REDIS_PASSWORD", "")
			cache, err := readcache.New(readcache.Config{})
			if err != nil {
				t.Fatal(err)
			}
			defer cache.Close()
			ctx := context.Background()
			calls := 0
			load := func() {
				t.Helper()
				_, err := readcache.Load(cache, ctx, []string{readcache.Friends(16), readcache.Profiles}, "friend-page", func(context.Context) (*user.GetUsersResponse, error) { calls++; return &user.GetUsersResponse{}, nil })
				if err != nil {
					t.Fatal(err)
				}
			}
			load()
			model := &profileModel{name: "old"}
			if action == "failed-rename" || action == "failed-delete" {
				model.writeErr = errors.New("database failed")
			}
			services := &svc.ServiceContext{UserModel: model, ReadCache: cache}
			if action == "delete" || action == "failed-delete" {
				_, err = NewDeleteUserLogic(ctx, services).DeleteUser(&user.DeleteUserRequest{Id: 17})
			} else {
				name := "new"
				if action == "phone-only" {
					name = ""
				}
				_, err = NewUpdateUserLogic(ctx, services).UpdateUser(&user.UpdateUserRequest{Id: 17, Name: name, Phone: "123"})
			}
			if (model.writeErr != nil) != (err != nil) {
				t.Fatal("wrong write result", err)
			}
			load()
			want := 2
			if action == "phone-only" || model.writeErr != nil {
				want = 1
			}
			if calls != want {
				t.Fatal("profile invalidation mismatch", action, calls)
			}
		})
	}
}

type stubProfilePublisher struct {
	events []profileevent.Event
	err    error
}

func (p *stubProfilePublisher) Publish(_ context.Context, event profileevent.Event) error {
	p.events = append(p.events, event)
	return p.err
}

func (p *stubProfilePublisher) Close() error { return nil }

func TestProfileWritesPublishKafkaEventsAndFallbackToTTLOnFailure(t *testing.T) {
	server := miniredis.RunT(t)
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
	t.Setenv("BAIYUN_READ_CACHE_HOST", server.Addr())
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	cache, err := readcache.New(readcache.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	ctx := context.Background()

	// 预热一条依赖全局 Profiles 的缓存，验证启用 Kafka 事件后不再广播失效全局 Profiles。
	globalLoads := 0
	loadGlobal := func() {
		t.Helper()
		_, err := readcache.Load(cache, ctx, []string{readcache.Friends(99), readcache.Profiles}, "global-check", func(context.Context) (*user.GetUsersResponse, error) {
			globalLoads++
			return &user.GetUsersResponse{}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	loadGlobal()

	pub := &stubProfilePublisher{}
	model := &profileModel{name: "old"}
	services := &svc.ServiceContext{UserModel: model, ReadCache: cache, ProfileProducer: pub}

	// 1. 只改手机号：不发事件。
	if _, err := NewUpdateUserLogic(ctx, services).UpdateUser(&user.UpdateUserRequest{Id: 17, Phone: "13800000000"}); err != nil {
		t.Fatal(err)
	}
	if len(pub.events) != 0 {
		t.Fatalf("phone-only update should not publish event: %+v", pub.events)
	}

	// 2. 改昵称且 Kafka 发送失败：不能改判已提交 MySQL 失败（靠 60s TTL 兜底），且不刷全局 Profiles。
	pub.err = errors.New("kafka unavailable")
	if _, err := NewUpdateUserLogic(ctx, services).UpdateUser(&user.UpdateUserRequest{Id: 17, Name: "newName"}); err != nil {
		t.Fatalf("kafka failure must not fail committed rename: %v", err)
	}
	if len(pub.events) != 1 || pub.events[0].Type != profileevent.TypeUpdated || pub.events[0].UserID != 17 {
		t.Fatalf("unexpected rename event: %+v", pub.events)
	}

	// 3. 删除用户且 Kafka 正常：发送 user_deleted 事件。
	pub.err = nil
	if _, err := NewDeleteUserLogic(ctx, services).DeleteUser(&user.DeleteUserRequest{Id: 17}); err != nil {
		t.Fatal(err)
	}
	if len(pub.events) != 2 || pub.events[1].Type != profileevent.TypeDeleted || pub.events[1].UserID != 17 {
		t.Fatalf("unexpected delete event: %+v", pub.events)
	}

	// 全局 Profiles 版本未被改写。
	loadGlobal()
	if globalLoads != 1 {
		t.Fatalf("expected global Profiles cache to stay untouched when Kafka events enabled, got loads=%d", globalLoads)
	}
}
