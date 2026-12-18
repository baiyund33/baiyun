package pgstore

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestUniqueViolationClassification(t *testing.T) {
	if !IsUniqueViolation(fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "23505"})) {
		t.Fatal("unique violation not recognized")
	}
	for _, err := range []error{nil, errors.New("23505"), &pgconn.PgError{Code: "23503"}} {
		if IsUniqueViolation(err) {
			t.Fatal("unrelated error treated as duplicate")
		}
	}
}

func TestInvalidConfig(t *testing.T) {
	t.Setenv("BAIYUN_TEST_CONFIG_DSN", "")
	for _, c := range []Config{{}, {DataSource: "postgres://%invalid"}, {DataSource: "host=127.0.0.1 port=17890", MaxOpenConns: -1}} {
		if _, err := Open(c, "BAIYUN_TEST_CONFIG_DSN"); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}

func TestPostgresConfigOverrideAndBoundedPool(t *testing.T) {
	dsn := os.Getenv("BAIYUN_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("未设置BAIYUN_TEST_POSTGRES_DSN")
	}
	t.Setenv("BAIYUN_TEST_CONFIG_DSN", dsn)
	conn, err := Open(Config{DataSource: "invalid ignored", MaxOpenConns: 3}, "BAIYUN_TEST_CONFIG_DSN")
	if err != nil {
		t.Fatal(err)
	}
	db, err := conn.RawDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if db.Stats().MaxOpenConnections != 3 {
		t.Fatal("pool not bounded")
	}
}
