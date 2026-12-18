// Package pgstore为用户与社交RPC提供PostgreSQL连接和错误分类。
package pgstore

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type Config struct {
	DataSource   string `json:",optional"`
	MaxOpenConns int    `json:",default=64"`
}

func Open(c Config, envKey string) (sqlx.SqlConn, error) {
	dsn := c.DataSource
	if override := os.Getenv(envKey); override != "" {
		dsn = override
	}
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("PostgreSQL DSN未配置，请设置对应BAIYUN_*_POSTGRES_DSN")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("PostgreSQL DSN格式无效")
	}
	// 配置块省略时保留有界默认值；负值拒绝，不能变成无限连接。
	if c.MaxOpenConns == 0 {
		c.MaxOpenConns = 64
	}
	if c.MaxOpenConns < 1 {
		return nil, errors.New("Postgres.MaxOpenConns必须大于0")
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(c.MaxOpenConns)
	db.SetMaxIdleConns(min(16, c.MaxOpenConns))
	db.SetConnMaxLifetime(time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, errors.New("PostgreSQL连接失败，请核对主机17890端口、凭据、库名及访问规则")
	}
	return sqlx.NewSqlConnFromDB(db), nil
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
