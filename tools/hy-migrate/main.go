// hy-migrate 在原有用户及社交库上增量初始化黑曜业务表。默认只演练。
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var files = []string{"account/rpc/models/account.sql", "account/rpc/models/inquiry.sql", "promotion/rpc/models/promotion.sql", "trade/rpc/models/trade.sql"}
var existing = []string{"user", "friend", "friend_request", "chat_group", "group_member"}
var added = []string{"market_account", "market_saved", "market_inquiry", "market_inquiry_message", "promotion_coupon", "promotion_user_coupon", "trade_order", "trade_notice"}

func script(root string) (string, string, error) {
	var b strings.Builder
	for _, name := range files {
		raw, e := os.ReadFile(filepath.Join(root, "apps", name))
		if e != nil {
			return "", "", e
		}
		s := strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
		if !strings.HasPrefix(s, "BEGIN;") || !strings.HasSuffix(s, "COMMIT;") {
			return "", "", errors.New("unexpected SQL envelope")
		}
		b.WriteString(strings.TrimSuffix(strings.TrimPrefix(s, "BEGIN;"), "COMMIT;"))
		b.WriteByte('\n')
	}
	return b.String(), fmt.Sprintf("%x", sha256.Sum256([]byte(b.String()))), nil
}

func counts(ctx context.Context, c *pgx.Conn, tables []string) (map[string]int64, error) {
	out := map[string]int64{}
	for _, name := range tables {
		var n int64
		if e := c.QueryRow(ctx, "select count(*) from "+pgx.Identifier{"public", name}.Sanitize()).Scan(&n); e != nil {
			return nil, e
		}
		out[name] = n
	}
	return out, nil
}

// 指定库名和独立 DSN 环境变量，避免意外采用本机默认连接。
func run(ctx context.Context, root, database string, apply bool) error {
	sql, sum, e := script(root)
	if e != nil {
		return e
	}
	dsn := os.Getenv("HY09_POSTGRES_DSN")
	if dsn == "" || database == "" {
		return errors.New("missing explicit target")
	}
	c, e := pgx.Connect(ctx, dsn)
	if e != nil {
		return e
	}
	defer c.Close(context.Background())
	var actual string
	if e = c.QueryRow(ctx, "select current_database()").Scan(&actual); e != nil {
		return e
	}
	if actual != database {
		return errors.New("wrong database")
	}
	before, e := counts(ctx, c, existing)
	if e != nil {
		return e
	}
	fmt.Printf("IM before: %v\n", before)
	tx, e := c.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(ctx, "SET LOCAL search_path=public; SET LOCAL lock_timeout='5s'; SELECT pg_advisory_xact_lock(9070709)"); e != nil {
		return e
	}
	var old int
	if e = tx.QueryRow(ctx, "select count(*) from unnest($1::text[]) as t(name) where to_regclass('public.'||name) is not null", added).Scan(&old); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS hy_schema_versions(version text PRIMARY KEY,digest text NOT NULL,applied_at timestamptz NOT NULL DEFAULT now())"); e != nil {
		return e
	}
	var prior string
	e = tx.QueryRow(ctx, "select digest from hy_schema_versions where version='HY-09'").Scan(&prior)
	switch {
	case errors.Is(e, pgx.ErrNoRows):
		if old != 0 {
			return errors.New("untracked market tables")
		}
		if _, e = tx.Exec(ctx, sql); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO hy_schema_versions(version,digest) VALUES('HY-09',$1)", sum); e != nil {
			return e
		}
	case e != nil:
		return e
	case prior != sum || old != len(added):
		return errors.New("version drift")
	}
	// 预编译检查关键列，旧表同名不能冒充部署成功。
	if _, e = tx.Exec(ctx, `SELECT id,phone,password_hash FROM "user" LIMIT 0;
 SELECT seller_id,reserved_order_id FROM market_account LIMIT 0;
 SELECT locked_order_id,used_at FROM promotion_user_coupon LIMIT 0;
 SELECT buyer_id,seller_id,expires_at FROM trade_order LIMIT 0;
 SELECT status,order_id FROM trade_notice LIMIT 0;`); e != nil {
		return e
	}
	if apply {
		e = tx.Commit(ctx)
	} else {
		e = tx.Rollback(ctx)
	}
	if e != nil {
		return e
	}
	after, e := counts(ctx, c, existing)
	if e != nil {
		return e
	}
	fmt.Printf("IM after: %v\n", after)
	if apply {
		market, err := counts(ctx, c, added)
		if err != nil {
			return err
		}
		fmt.Printf("HY-09 applied: %v\n", market)
	} else {
		var n int
		if e = c.QueryRow(ctx, "select count(*) from unnest($1::text[]) as t(name) where to_regclass('public.'||name) is not null", added).Scan(&n); e != nil {
			return e
		}
		if n != old {
			return errors.New("rollback mismatch")
		}
		fmt.Printf("HY-09 rehearsal rolled back, original tables=%d\n", old)
	}
	return nil
}
func main() {
	root := flag.String("root", ".", "含 apps 建表脚本的目录")
	db := flag.String("database", "", "必须匹配实际目标库名")
	apply := flag.Bool("apply", false, "确认提交，省略则回滚")
	project := flag.String("prepare", "", "现有 Compose 根目录，仅生成运行配置")
	runtime := flag.String("runtime", "", "仅供服务端使用的私有运行目录")
	origin := flag.String("origin", "", "单站来源，需含协议和非默认端口")
	flag.Parse()
	if *project != "" {
		if *runtime == "" || *apply || prepare(*project, *runtime, *origin) != nil {
			fmt.Fprintln(os.Stderr, "HY-09 配置失败，核对来源、运行目录、四个服务令牌密钥和 WS 配置")
			os.Exit(1)
		}
		fmt.Println("HY-09 runtime configured")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if e := run(ctx, *root, *db, *apply); e != nil {
		// 驱动错误可能含 DSN 或个人数据。
		var pg *pgconn.PgError
		if errors.As(e, &pg) {
			fmt.Fprintln(os.Stderr, "HY-09 SQLSTATE", pg.Code)
		} else {
			fmt.Fprintln(os.Stderr, "HY-09 失败，请核对数据库、脚本、目标表及版本", fmt.Sprintf("%T", e))
		}
		os.Exit(1)
	}
}
