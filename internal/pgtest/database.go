// Package pgtest只供集成测试使用，每次在测试数据库中创建独立schema。
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func Database(t *testing.T, schemaFiles ...string) sqlx.SqlConn {
	t.Helper()
	dsn := os.Getenv("BAIYUN_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("未设置BAIYUN_TEST_POSTGRES_DSN，跳过真实PostgreSQL集成测试")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("测试DSN格式无效")
	}
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = admin.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	token := make([]byte, 10)
	if _, err = rand.Read(token); err != nil {
		t.Fatal(err)
	}
	schema := "baiyun_it_" + hex.EncodeToString(token)
	if _, err = admin.ExecContext(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanupCtx, "drop schema "+schema+" cascade"); err != nil {
			t.Error(err)
		}
	})
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = db.Close() })
	for _, file := range schemaFiles {
		ddl, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(ddl)); err != nil {
			t.Fatalf("初始化%s: %v", file, err)
		}
	}
	return sqlx.NewSqlConnFromDB(db)
}

// ExecFile用于验证导入后序列校准脚本，只作用于本测试schema。
func ExecFile(t *testing.T, conn sqlx.SqlConn, file string) {
	t.Helper()
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	db, err := conn.RawDB()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(context.Background(), string(body)); err != nil {
		t.Fatal(err)
	}
}
