// PostgreSQL CRUD，迁自 goctl 1.10.2 骨架；请勿用 MySQL 生成命令覆盖。
package models

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const friendRequestRows = "id,from_user_id,to_user_id,message,status,created_at,updated_at"

type (
	friendRequestModel interface {
		Insert(ctx context.Context, data *FriendRequest) (int64, error)
		FindOne(ctx context.Context, id int64) (*FriendRequest, error)
		FindOneByFromUserIdToUserId(ctx context.Context, fromUserId int64, toUserId int64) (*FriendRequest, error)
		Update(ctx context.Context, data *FriendRequest) error
		Delete(ctx context.Context, id int64) error
	}

	defaultFriendRequestModel struct {
		conn  sqlx.SqlConn
		table string
	}

	FriendRequest struct {
		Id         int64     `db:"id"`           // 申请ID
		FromUserId int64     `db:"from_user_id"` // 申请人ID
		ToUserId   int64     `db:"to_user_id"`   // 接收人ID
		Message    string    `db:"message"`      // 申请附言
		Status     int64     `db:"status"`       // 0待处理 1已接受 2已拒绝
		CreatedAt  time.Time `db:"created_at"`
		UpdatedAt  time.Time `db:"updated_at"`
	}
)

func newFriendRequestModel(conn sqlx.SqlConn) *defaultFriendRequestModel {
	return &defaultFriendRequestModel{
		conn:  conn,
		table: "friend_request",
	}
}

func (m *defaultFriendRequestModel) Delete(ctx context.Context, id int64) error {
	query := fmt.Sprintf("delete from %s where id = $1", m.table)
	_, err := m.conn.ExecCtx(ctx, query, id)
	return err
}

func (m *defaultFriendRequestModel) FindOne(ctx context.Context, id int64) (*FriendRequest, error) {
	query := fmt.Sprintf("select %s from %s where id = $1 limit 1", friendRequestRows, m.table)
	var resp FriendRequest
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

func (m *defaultFriendRequestModel) FindOneByFromUserIdToUserId(ctx context.Context, fromUserId int64, toUserId int64) (*FriendRequest, error) {
	var resp FriendRequest
	query := fmt.Sprintf("select %s from %s where from_user_id = $1 and to_user_id = $2 limit 1", friendRequestRows, m.table)
	err := m.conn.QueryRowCtx(ctx, &resp, query, fromUserId, toUserId)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultFriendRequestModel) Insert(ctx context.Context, data *FriendRequest) (int64, error) {
	query := fmt.Sprintf("insert into %s (from_user_id,to_user_id,message,status) values ($1,$2,$3,$4) returning id", m.table)
	var id int64
	err := m.conn.QueryRowCtx(ctx, &id, query, data.FromUserId, data.ToUserId, data.Message, data.Status)
	return id, err
}

func (m *defaultFriendRequestModel) Update(ctx context.Context, data *FriendRequest) error {
	query := fmt.Sprintf("update %s set from_user_id=$1,to_user_id=$2,message=$3,status=$4,updated_at=clock_timestamp() where id=$5", m.table)
	_, err := m.conn.ExecCtx(ctx, query, data.FromUserId, data.ToUserId, data.Message, data.Status, data.Id)
	return err
}

func (m *defaultFriendRequestModel) tableName() string {
	return m.table
}
