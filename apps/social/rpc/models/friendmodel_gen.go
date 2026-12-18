// PostgreSQL CRUD，迁自 goctl 1.10.2 骨架；请勿用 MySQL 生成命令覆盖。
package models

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const friendRows = "id,user_id,friend_user_id,created_at"

type (
	friendModel interface {
		Insert(ctx context.Context, data *Friend) (int64, error)
		FindOne(ctx context.Context, id int64) (*Friend, error)
		FindOneByUserIdFriendUserId(ctx context.Context, userId int64, friendUserId int64) (*Friend, error)
		Update(ctx context.Context, data *Friend) error
		Delete(ctx context.Context, id int64) error
	}

	defaultFriendModel struct {
		conn  sqlx.SqlConn
		table string
	}

	Friend struct {
		Id           int64     `db:"id"`
		UserId       int64     `db:"user_id"`        // 用户ID
		FriendUserId int64     `db:"friend_user_id"` // 好友ID
		CreatedAt    time.Time `db:"created_at"`
	}
)

func newFriendModel(conn sqlx.SqlConn) *defaultFriendModel {
	return &defaultFriendModel{
		conn:  conn,
		table: "friend",
	}
}

func (m *defaultFriendModel) Delete(ctx context.Context, id int64) error {
	query := fmt.Sprintf("delete from %s where id = $1", m.table)
	_, err := m.conn.ExecCtx(ctx, query, id)
	return err
}

func (m *defaultFriendModel) FindOne(ctx context.Context, id int64) (*Friend, error) {
	query := fmt.Sprintf("select %s from %s where id = $1 limit 1", friendRows, m.table)
	var resp Friend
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

func (m *defaultFriendModel) FindOneByUserIdFriendUserId(ctx context.Context, userId int64, friendUserId int64) (*Friend, error) {
	var resp Friend
	query := fmt.Sprintf("select %s from %s where user_id = $1 and friend_user_id = $2 limit 1", friendRows, m.table)
	err := m.conn.QueryRowCtx(ctx, &resp, query, userId, friendUserId)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		// 明确处理了“没找到”：就返回nil和ErrNotFound，调用方可以根据ErrNotFound来判断是否存在好友关系，
		//而不是直接返回nil和nil，这样调用方就无法区分“没找到”和“查询出错”两种情况。
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultFriendModel) Insert(ctx context.Context, data *Friend) (int64, error) {
	query := fmt.Sprintf("insert into %s (user_id,friend_user_id) values ($1,$2) returning id", m.table)
	var id int64
	err := m.conn.QueryRowCtx(ctx, &id, query, data.UserId, data.FriendUserId)
	return id, err
}

func (m *defaultFriendModel) Update(ctx context.Context, data *Friend) error {
	query := fmt.Sprintf("update %s set user_id=$1,friend_user_id=$2 where id=$3", m.table)
	_, err := m.conn.ExecCtx(ctx, query, data.UserId, data.FriendUserId, data.Id)
	return err
}

func (m *defaultFriendModel) tableName() string {
	return m.table
}
