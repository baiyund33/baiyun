// PostgreSQL CRUD，迁自 goctl 1.10.2 骨架；请勿用 MySQL 生成命令覆盖。
package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const userRows = "id,name,phone,password_hash,created_at,updated_at"

type (
	userModel interface {
		Insert(ctx context.Context, data *User) (int64, error)
		FindOne(ctx context.Context, id int64) (*User, error)
		FindOneByPhone(ctx context.Context, phone string) (*User, error)
		Update(ctx context.Context, data *User) error
		Delete(ctx context.Context, id int64) error
	}

	defaultUserModel struct {
		conn  sqlx.SqlConn
		table string
	}

	User struct {
		Id           int64     `db:"id"`            // 用户编号
		Name         string    `db:"name"`          // 用户名
		Phone        string    `db:"phone"`         // 手机号
		PasswordHash string    `db:"password_hash"` // 密码哈希
		CreatedAt    time.Time `db:"created_at"`
		UpdatedAt    time.Time `db:"updated_at"`
	}
)

func newUserModel(conn sqlx.SqlConn) *defaultUserModel {
	return &defaultUserModel{
		conn:  conn,
		table: "\"user\"",
	}
}

func (m *defaultUserModel) Delete(ctx context.Context, id int64) error {
	query := fmt.Sprintf("delete from %s where id = $1", m.table)
	_, err := m.conn.ExecCtx(ctx, query, id)
	return err
}

func (m *defaultUserModel) FindOne(ctx context.Context, id int64) (*User, error) {
	query := fmt.Sprintf("select %s from %s where id = $1 limit 1", userRows, m.table)
	var resp User
	err := m.conn.QueryRowCtx(ctx, &resp, query, id)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultUserModel) FindOneByPhone(ctx context.Context, phone string) (*User, error) {
	var resp User
	query := fmt.Sprintf("select %s from %s where phone = $1 limit 1", userRows, m.table)
	err := m.conn.QueryRowCtx(ctx, &resp, query, phone)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultUserModel) Insert(ctx context.Context, data *User) (int64, error) {
	query := fmt.Sprintf("insert into %s (name,phone,password_hash) values ($1,$2,$3) on conflict (phone) do nothing returning id", m.table)
	var id int64
	err := m.conn.QueryRowCtx(ctx, &id, query, data.Name, data.Phone, data.PasswordHash)
	if errors.Is(err, sqlx.ErrNotFound) {
		// 手机号冲突在SQL内正常结束，无返回行不计入sqlx数据库故障。
		// 在sqlx返回后转换成既有唯一冲突类型，兼容注册逻辑的AlreadyExists映射。
		// 此错误由模型构造，不是PostgreSQL执行失败；其他约束/连接错误仍原样返回。
		return 0, &pgconn.PgError{
			Code: "23505", ConstraintName: "uk_phone", Message: "手机号已注册",
		}
	}
	return id, err
}

func (m *defaultUserModel) Update(ctx context.Context, data *User) error {
	query := fmt.Sprintf("update %s set name=$1,phone=$2,password_hash=$3,updated_at=clock_timestamp() where id=$4", m.table)
	_, err := m.conn.ExecCtx(ctx, query, data.Name, data.Phone, data.PasswordHash, data.Id)
	return err
}

func (m *defaultUserModel) tableName() string {
	return m.table
}
