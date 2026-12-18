// PostgreSQL CRUD，迁自 goctl 1.10.2 骨架；请勿用 MySQL 生成命令覆盖。
package models

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const groupMemberRows = "id,group_id,user_id,role,created_at"

type (
	groupMemberModel interface {
		Insert(ctx context.Context, data *GroupMember) (int64, error)
		FindOne(ctx context.Context, id int64) (*GroupMember, error)
		FindOneByGroupIdUserId(ctx context.Context, groupId int64, userId int64) (*GroupMember, error)
		Update(ctx context.Context, data *GroupMember) error
		Delete(ctx context.Context, id int64) error
	}

	defaultGroupMemberModel struct {
		conn  sqlx.SqlConn
		table string
	}

	GroupMember struct {
		Id        int64     `db:"id"`
		GroupId   int64     `db:"group_id"`   // 群ID
		UserId    int64     `db:"user_id"`    // 成员用户ID
		Role      int64     `db:"role"`       // 0普通成员，1群主
		CreatedAt time.Time `db:"created_at"` // 本次入群时间
	}
)

func newGroupMemberModel(conn sqlx.SqlConn) *defaultGroupMemberModel {
	return &defaultGroupMemberModel{
		conn:  conn,
		table: "group_member",
	}
}

func (m *defaultGroupMemberModel) Delete(ctx context.Context, id int64) error {
	query := fmt.Sprintf("delete from %s where id = $1", m.table)
	_, err := m.conn.ExecCtx(ctx, query, id)
	return err
}

func (m *defaultGroupMemberModel) FindOne(ctx context.Context, id int64) (*GroupMember, error) {
	query := fmt.Sprintf("select %s from %s where id = $1 limit 1", groupMemberRows, m.table)
	var resp GroupMember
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

func (m *defaultGroupMemberModel) FindOneByGroupIdUserId(ctx context.Context, groupId int64, userId int64) (*GroupMember, error) {
	var resp GroupMember
	query := fmt.Sprintf("select %s from %s where group_id = $1 and user_id = $2 limit 1", groupMemberRows, m.table)
	err := m.conn.QueryRowCtx(ctx, &resp, query, groupId, userId)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultGroupMemberModel) Insert(ctx context.Context, data *GroupMember) (int64, error) {
	query := fmt.Sprintf("insert into %s (group_id,user_id,role) values ($1,$2,$3) returning id", m.table)
	var id int64
	err := m.conn.QueryRowCtx(ctx, &id, query, data.GroupId, data.UserId, data.Role)
	return id, err
}

func (m *defaultGroupMemberModel) Update(ctx context.Context, data *GroupMember) error {
	query := fmt.Sprintf("update %s set group_id=$1,user_id=$2,role=$3 where id=$4", m.table)
	_, err := m.conn.ExecCtx(ctx, query, data.GroupId, data.UserId, data.Role, data.Id)
	return err
}

func (m *defaultGroupMemberModel) tableName() string {
	return m.table
}
