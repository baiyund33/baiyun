package models

import (
	"context"
	"errors"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"strings"
)

var _ GroupMemberModel = (*customGroupMemberModel)(nil)

type (
	// GroupMemberModel is an interface to be customized, add more methods here,
	// and implement the added methods in customGroupMemberModel.
	GroupMemberModel interface {
		InsertBatch(ctx context.Context, groupID int64, userIDs []int64, ownerID int64) error
		groupMemberModel
		withSession(session sqlx.Session) GroupMemberModel
	}

	customGroupMemberModel struct {
		*defaultGroupMemberModel
	}
)

// 占位符批量写入；Model绑定session时，整批属于同一事务。
func (m *customGroupMemberModel) InsertBatch(ctx context.Context, groupID int64, ids []int64, ownerID int64) error {
	if len(ids) == 0 {
		return nil
	}
	if groupID <= 0 || ownerID <= 0 || len(ids) > MaxGroupMembers {
		return errors.New("invalid group member batch")
	}
	values := make([]string, len(ids))
	args := make([]any, 0, len(ids)*3)
	for i, id := range ids {
		if id <= 0 {
			return errors.New("invalid member id")
		}
		role := int64(0)
		if id == ownerID {
			role = 1
		}
		values[i] = fmt.Sprintf("($%d,$%d,$%d)", i*3+1, i*3+2, i*3+3)
		args = append(args, groupID, id, role)
	}
	_, err := m.conn.ExecCtx(ctx, "insert into group_member (group_id,user_id,role) values "+strings.Join(values, ","), args...)
	return err
}

// NewGroupMemberModel returns a model for the database table.
func NewGroupMemberModel(conn sqlx.SqlConn) GroupMemberModel {
	return &customGroupMemberModel{
		defaultGroupMemberModel: newGroupMemberModel(conn),
	}
}

func (m *customGroupMemberModel) withSession(session sqlx.Session) GroupMemberModel {
	return NewGroupMemberModel(sqlx.NewSqlConnFromSession(session))
}
