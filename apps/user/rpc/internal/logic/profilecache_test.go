package logic

import (
	"context"
	"errors"
	"testing"

	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/models"
	"baiyun/apps/user/rpc/user"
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
