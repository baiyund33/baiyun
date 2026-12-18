// db-migrate仅在维护停写窗口将用户或社交表复制到空PostgreSQL目标。
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type table struct {
	name    string
	columns []string
}

var userTables = []table{{"user", []string{"id", "name", "phone", "password_hash", "created_at", "updated_at"}}}
var socialTables = []table{
	{"friend", []string{"id", "user_id", "friend_user_id", "created_at"}},
	{"friend_request", []string{"id", "from_user_id", "to_user_id", "message", "status", "created_at", "updated_at"}},
	{"chat_group", []string{"id", "name", "owner_user_id", "status", "created_at", "updated_at"}},
	{"group_member", []string{"id", "group_id", "user_id", "role", "created_at"}},
}

func main() {
	scope := flag.String("scope", "", "user或social，每次仅迁移一个实际源库")
	sourceKey := flag.String("source-env", "BAIYUN_MIGRATE_MYSQL_DSN", "源MySQL DSN环境变量名")
	targetKey := flag.String("target-env", "BAIYUN_MIGRATE_POSTGRES_DSN", "目标PostgreSQL DSN环境变量名")
	confirm := flag.Bool("confirm-write", false, "确认源端已停写、目标为独立空表，允许写入目标")
	flag.Parse()
	tables := userTables
	if *scope == "social" {
		tables = socialTables
	} else if *scope != "user" {
		fmt.Fprintln(os.Stderr, "--scope必须为user或social")
		os.Exit(2)
	}
	if !*confirm {
		fmt.Fprintln(os.Stderr, "未执行迁移：请先停写、备份并确认目标为空，再指定--confirm-write")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := run(ctx, os.Getenv(*sourceKey), os.Getenv(*targetKey), tables); err != nil {
		// 不输出底层错误，避免数据库错误正文中携带手机号、哈希或连接凭据。
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("迁移完成；未修改源库，目标行数已核对并校准序列。请继续业务验收。")
}

func run(ctx context.Context, sourceDSN, targetDSN string, tables []table) error {
	if sourceDSN == "" || targetDSN == "" {
		return errors.New("请通过环境变量提供源和目标DSN")
	}
	sourceCfg, err := mysql.ParseDSN(sourceDSN)
	if err != nil {
		return errors.New("源MySQL DSN格式无效")
	}
	sourceCfg.ParseTime = true
	// MySQL TIMESTAMP按UTC会话读取，并以UTC解释，避免导入时偏移八小时。
	sourceCfg.Loc = time.UTC
	if sourceCfg.Params == nil {
		sourceCfg.Params = map[string]string{}
	}
	sourceCfg.Params["time_zone"] = "'+00:00'"
	sourceCfg.Timeout = 5 * time.Second
	sourceCfg.ReadTimeout = 30 * time.Second
	sourceCfg.WriteTimeout = 30 * time.Second
	source, err := sql.Open("mysql", sourceCfg.FormatDSN())
	if err != nil {
		return errors.New("创建源连接失败")
	}
	defer source.Close()
	cfg, err := pgx.ParseConfig(targetDSN)
	if err != nil {
		return errors.New("目标PostgreSQL DSN格式无效")
	}
	target := stdlib.OpenDB(*cfg)
	defer target.Close()
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if source.PingContext(probe) != nil || target.PingContext(probe) != nil {
		return errors.New("连接源或目标失败，请核对地址、端口与认证")
	}
	// 源端只读一致性快照；仍要求所有写入者停止，便于两个服务库的一致切换。
	src, err := source.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return errors.New("建立源只读快照失败")
	}
	defer src.Rollback()
	dst, err := target.BeginTx(ctx, nil)
	if err != nil {
		return errors.New("建立目标事务失败")
	}
	defer dst.Rollback()
	for _, t := range tables {
		// 固定表名来自源码白名单，排他锁后再判空，防止导入期间业务写入。
		if _, err = dst.ExecContext(ctx, "lock table "+pgx.Identifier{t.name}.Sanitize()+" in access exclusive mode"); err != nil {
			return fmt.Errorf("锁定目标表%s失败，检查建表和权限", t.name)
		}
	}
	for _, t := range tables {
		var count int64
		if err = dst.QueryRowContext(ctx, "select count(*) from "+pgx.Identifier{t.name}.Sanitize()).Scan(&count); err != nil {
			return fmt.Errorf("读取目标表%s失败", t.name)
		}
		if count != 0 {
			return fmt.Errorf("目标表%s非空，拒绝覆盖或追加", t.name)
		}
	}
	for _, t := range tables {
		if err = copyTable(ctx, src, dst, t); err != nil {
			return err
		}
	}
	if err = dst.Commit(); err != nil {
		return errors.New("目标提交未获成功确认：结果可能未知，请核对目标数据，禁止盲目重跑")
	}
	return nil
}

func copyTable(ctx context.Context, src, dst *sql.Tx, t table) error {
	quoted := make([]string, len(t.columns))
	params := make([]string, len(t.columns))
	for i, c := range t.columns {
		quoted[i] = pgx.Identifier{c}.Sanitize()
		params[i] = fmt.Sprintf("$%d", i+1)
	}
	query := "select `" + strings.Join(t.columns, "`,`") + "` from `" + t.name + "` order by `id`"
	rows, err := src.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("读取源表%s失败", t.name)
	}
	defer rows.Close()
	insert := "insert into " + pgx.Identifier{t.name}.Sanitize() + " (" + strings.Join(quoted, ",") + ") values (" + strings.Join(params, ",") + ")"
	var copied int64
	var maxID int64
	for rows.Next() {
		values := make([]any, len(t.columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return fmt.Errorf("解析源表%s失败", t.name)
		}
		for i, v := range values {
			if b, ok := v.([]byte); ok {
				values[i] = string(b)
			}
		}
		if id, ok := values[0].(int64); !ok || id <= 0 {
			return fmt.Errorf("源表%s有不支持的主键，已取消迁移", t.name)
		} else {
			maxID = id
		}
		if _, err = dst.ExecContext(ctx, insert, values...); err != nil {
			return fmt.Errorf("导入目标表%s失败，已取消事务；检查类型、长度和唯一约束", t.name)
		}
		copied++
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("读取源表%s中断", t.name)
	}
	var sourceCount, targetCount int64
	if err = src.QueryRowContext(ctx, "select count(*) from `"+t.name+"`").Scan(&sourceCount); err != nil {
		return fmt.Errorf("统计源表%s失败", t.name)
	}
	if err = dst.QueryRowContext(ctx, "select count(*) from "+pgx.Identifier{t.name}.Sanitize()).Scan(&targetCount); err != nil {
		return fmt.Errorf("统计目标表%s失败", t.name)
	}
	if copied != sourceCount || copied != targetCount {
		return fmt.Errorf("表%s行数核对不一致", t.name)
	}
	seqName := pgx.Identifier{t.name}.Sanitize()
	next := maxID
	if next == 0 {
		next = 1
	}
	if _, err = dst.ExecContext(ctx, "select setval(pg_get_serial_sequence($1,'id'),$2,$3)", seqName, next, copied > 0); err != nil {
		return fmt.Errorf("校准表%s序列失败", t.name)
	}
	if _, err = dst.ExecContext(ctx, "analyze "+seqName); err != nil {
		return fmt.Errorf("更新表%s统计信息失败", t.name)
	}
	fmt.Printf("%s：复制%d行，行数核对通过，序列已校准（等待最终提交）。\n", t.name, copied)
	return nil
}
