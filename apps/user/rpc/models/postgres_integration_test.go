package models

import (
	"context"
	"testing"
	"time"

	"baiyun/internal/pgtest"
	"baiyun/pkg/pgstore"
)

func TestPostgresUserLifecycle(t *testing.T) {
	conn := pgtest.Database(t, "user.sql")
	model := NewUserModel(conn)
	ctx := context.Background()
	id, err := model.Insert(ctx, &User{Name: "测试用户", Phone: "it-phone", PasswordHash: "unchanged-hash"})
	if err != nil || id <= 0 {
		t.Fatalf("insert: %d %v", id, err)
	}
	user, err := model.FindOneByPhone(ctx, "it-phone")
	if err != nil || user.Id != id {
		t.Fatalf("find: %v", err)
	}
	original := user.UpdatedAt
	time.Sleep(2 * time.Millisecond)
	// 单独更新phone、name，以及同时更新，验证动态参数编号。
	if err = model.UpdateFields(ctx, id, "", "new-phone"); err != nil {
		t.Fatal(err)
	}
	if err = model.UpdateFields(ctx, id, "新昵称", ""); err != nil {
		t.Fatal(err)
	}
	if err = model.UpdateFields(ctx, id, "最终昵称", "final-phone"); err != nil {
		t.Fatal(err)
	}
	user, err = model.FindOne(ctx, id)
	if err != nil || user.Name != "最终昵称" || user.Phone != "final-phone" || user.PasswordHash != "unchanged-hash" || !user.UpdatedAt.After(original) {
		t.Fatalf("update: %+v %v", user, err)
	}
	rows, err := model.FindByIDs(ctx, []int64{id, id + 1})
	if err != nil || len(rows) != 1 {
		t.Fatalf("batch: %v", err)
	}
	if _, err = model.Insert(ctx, &User{Name: "重复", Phone: "final-phone"}); !pgstore.IsUniqueViolation(err) {
		t.Fatalf("duplicate: %v", err)
	}
	if err = model.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = model.Delete(ctx, id); err != ErrNotFound {
		t.Fatalf("delete missing: %v", err)
	}
	// 导入的显式ID不会自动推进identity序列；执行交付的校准脚本后不能冲突。
	if _, err = conn.ExecCtx(ctx, `insert into "user" (id,name,phone) values (9000,'导入','import-phone')`); err != nil {
		t.Fatal(err)
	}
	pgtest.ExecFile(t, conn, "../../../../deploy/postgresql/reset-user-sequence.sql")
	if id, err = model.Insert(ctx, &User{Name: "导入后", Phone: "after-import"}); err != nil || id <= 9000 {
		t.Fatalf("sequence: %d %v", id, err)
	}
}
