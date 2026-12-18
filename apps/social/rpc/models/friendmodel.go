package models

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ FriendModel = (*customFriendModel)(nil)

type (
	// FriendModel is an interface to be customized, add more methods here,
	// and implement the added methods in customFriendModel.
	FriendModel interface {
		friendModel
		withSession(session sqlx.Session) FriendModel

		CreatePair(ctx context.Context, session sqlx.Session, userA, userB int64) error

		// 分页查询某用户的好友关系。
		FindByUserID(ctx context.Context, userID, limit, offset int64) ([]*Friend, error)

		// 统计该用户的好友数量。
		CountByUserID(ctx context.Context, userID int64) (int64, error)

		// 单向删除好友，返回是否实际删除了一条记录。
		DeleteByUserID(ctx context.Context, userID, friendUserID int64) (bool, error)
		AreMutualFriends(ctx context.Context, userID int64, friendIDs []int64) (bool, error)

		// 游标分批查询将 friendUserID 登记为好友的 user_id 列表（依赖 idx_friend_user 覆盖索引）。
		FindFollowerIDsAfter(ctx context.Context, friendUserID, afterUserID, limit int64) ([]int64, error)
	}

	customFriendModel struct {
		*defaultFriendModel
	}
)

// 一次检查整批双向关系，避免邀请20人时往返数据库40次。
func (m *customFriendModel) AreMutualFriends(ctx context.Context, userID int64, ids []int64) (bool, error) {
	if userID <= 0 || len(ids) > 100 {
		return false, errors.New("好友批次参数无效")
	}
	if len(ids) == 0 {
		return true, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+1)
	args = append(args, userID)
	for i, id := range ids {
		if id <= 0 || id == userID {
			return false, errors.New("好友ID无效")
		}
		placeholders[i] = fmt.Sprintf("$%d", i+2)
		args = append(args, id)
	}
	query := "select count(*) from friend f join friend r on r.user_id=f.friend_user_id and r.friend_user_id=f.user_id where f.user_id=$1 and f.friend_user_id in (" + strings.Join(placeholders, ",") + ")"
	var count int64
	err := m.conn.QueryRowCtx(ctx, &count, query, args...)
	return count == int64(len(ids)), err
}

// NewFriendModel returns a model for the database table.
func NewFriendModel(conn sqlx.SqlConn) FriendModel {
	return &customFriendModel{
		defaultFriendModel: newFriendModel(conn),
	}
}

// 建立双方好友关系，已存在的关系保持不变。
func (m *customFriendModel) CreatePair(
	ctx context.Context,
	session sqlx.Session,
	userA, userB int64,
) error {
	// 固定双向关系的写入顺序，降低并发死锁风险。
	if userA > userB {
		userA, userB = userB, userA
	}

	query := fmt.Sprintf(
		"insert into %s (user_id, friend_user_id) "+
			"values ($1, $2), ($3, $4) "+
			"on conflict (user_id,friend_user_id) do nothing", // 已存在的好友关系保持不变。
		m.table,
	)

	_, err := session.ExecCtx(ctx, query, userA, userB, userB, userA)
	return err
}

// 分页查询某用户的好友列表
func (m *customFriendModel) FindByUserID(ctx context.Context, userID, limit, offset int64) ([]*Friend, error) {
	query := fmt.Sprintf(
		"select %s from %s where user_id = $1 order by id desc limit $2 offset $3",
		friendRows, m.table,
	)
	friends := make([]*Friend, 0)
	err := m.conn.QueryRowsCtx(ctx, &friends, query, userID, limit, offset)
	return friends, err
}

// 统计该用户的好友数量。
func (m *customFriendModel) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	query := fmt.Sprintf(
		"select count(*) from %s where user_id = $1",
		m.table,
	)
	var total int64
	err := m.conn.QueryRowCtx(ctx, &total, query, userID)
	if err != nil {
		return 0, err
	}
	return total, nil
}

func (m *customFriendModel) DeleteByUserID(ctx context.Context, userID, friendUserID int64) (bool, error) {

	query := fmt.Sprintf(
		"delete from %s where user_id = $1 and friend_user_id = $2",
		m.table,
	)
	result, err := m.conn.ExecCtx(ctx, query, userID, friendUserID)
	if err != nil {
		return false, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rowsAffected == 1, nil
}

func (m *customFriendModel) FindFollowerIDsAfter(ctx context.Context, friendUserID, afterUserID, limit int64) ([]int64, error) {
	if friendUserID <= 0 || afterUserID < 0 || limit < 1 || limit > 1000 {
		return nil, errors.New("好友反查分页参数无效")
	}
	query := fmt.Sprintf(
		"select user_id from %s where friend_user_id = $1 and user_id > $2 order by user_id asc limit $3",
		m.table,
	)
	ids := make([]int64, 0)
	err := m.conn.QueryRowsCtx(ctx, &ids, query, friendUserID, afterUserID, limit)
	return ids, err
}

func (m *customFriendModel) withSession(session sqlx.Session) FriendModel {
	return NewFriendModel(sqlx.NewSqlConnFromSession(session))
}
