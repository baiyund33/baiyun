// PostgreSQL CRUD，迁自 goctl 1.10.2 骨架；请勿用 MySQL 生成命令覆盖。
package models

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const chatGroupRows = "id,name,owner_user_id,status,created_at,updated_at"

type (
	chatGroupModel interface {
		Insert(ctx context.Context, data *ChatGroup) (int64, error)
		FindOne(ctx context.Context, id int64) (*ChatGroup, error)
		Update(ctx context.Context, data *ChatGroup) error
		Delete(ctx context.Context, id int64) error
	}

	defaultChatGroupModel struct {
		conn  sqlx.SqlConn
		table string
	}

	ChatGroup struct {
		Id          int64     `db:"id"`            // 群ID
		Name        string    `db:"name"`          // 群名称
		OwnerUserId int64     `db:"owner_user_id"` // 群主用户ID
		Status      int64     `db:"status"`        // 0正常，1已解散
		CreatedAt   time.Time `db:"created_at"`
		UpdatedAt   time.Time `db:"updated_at"`
	}
)

func newChatGroupModel(conn sqlx.SqlConn) *defaultChatGroupModel {
	return &defaultChatGroupModel{
		conn:  conn,
		table: "chat_group",
	}
}

func (m *defaultChatGroupModel) Delete(ctx context.Context, id int64) error {
	query := fmt.Sprintf("delete from %s where id = $1", m.table)
	_, err := m.conn.ExecCtx(ctx, query, id)
	return err
}

func (m *defaultChatGroupModel) FindOne(ctx context.Context, id int64) (*ChatGroup, error) {
	query := fmt.Sprintf("select %s from %s where id = $1 limit 1", chatGroupRows, m.table)
	var resp ChatGroup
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

func (m *defaultChatGroupModel) Insert(ctx context.Context, data *ChatGroup) (int64, error) {
	query := fmt.Sprintf("insert into %s (name,owner_user_id,status) values ($1,$2,$3) returning id", m.table)
	var id int64
	err := m.conn.QueryRowCtx(ctx, &id, query, data.Name, data.OwnerUserId, data.Status)
	return id, err
}

func (m *defaultChatGroupModel) Update(ctx context.Context, data *ChatGroup) error {
	query := fmt.Sprintf("update %s set name=$1,owner_user_id=$2,status=$3,updated_at=clock_timestamp() where id=$4", m.table)
	_, err := m.conn.ExecCtx(ctx, query, data.Name, data.OwnerUserId, data.Status, data.Id)
	return err
}

func (m *defaultChatGroupModel) tableName() string {
	return m.table
}
