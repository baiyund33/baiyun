package models

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const MaxGroupMembers = 100

var (
	ErrGroupNotFound         = errors.New("group not found")
	ErrGroupDenied           = errors.New("not a group member")
	ErrGroupOwnerRequired    = errors.New("group owner required")
	ErrGroupOwnerCannotLeave = errors.New("owner cannot leave")
	ErrGroupFull             = errors.New("group member limit reached")
)

// GroupStore集中处理群与成员的事务，不在logic里拼SQL。
type GroupStore interface {
	Create(context.Context, int64, string, []int64) (*ChatGroup, error)
	List(context.Context, int64, int64, int64) ([]*ChatGroup, error)
	Members(context.Context, int64, int64) (*ChatGroup, []*GroupMember, error)
	Invite(context.Context, int64, int64, []int64) error
	Leave(context.Context, int64, int64) error
	Dissolve(context.Context, int64, int64) error
}

type groupStore struct{ conn sqlx.SqlConn }

func NewGroupStore(conn sqlx.SqlConn) GroupStore { return &groupStore{conn: conn} }

func (m *groupStore) Create(ctx context.Context, owner int64, name string, ids []int64) (*ChatGroup, error) {
	var group *ChatGroup
	err := m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		conn := sqlx.NewSqlConnFromSession(session)
		groups, members := NewChatGroupModel(conn), NewGroupMemberModel(conn)
		id, err := groups.Insert(ctx, &ChatGroup{Name: name, OwnerUserId: owner})
		if err != nil {
			return err
		}
		// 群主必须也是成员；任意插入失败都会回滚整次创建。
		all := append([]int64{owner}, ids...)
		sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
		if err = members.InsertBatch(ctx, id, all, owner); err != nil {
			return err
		}
		group, err = groups.FindOne(ctx, id)
		return err
	})
	return group, err
}

func (m *groupStore) List(ctx context.Context, userID, beforeID, limit int64) ([]*ChatGroup, error) {
	list := make([]*ChatGroup, 0)
	query := "select g.id,g.name,g.owner_user_id,g.status,g.created_at,g.updated_at from chat_group g join group_member m on m.group_id=g.id where m.user_id=$1 and g.status=0"
	args := []any{userID}
	if beforeID > 0 {
		query += " and g.id<$2"
		args = append(args, beforeID)
	}
	query += fmt.Sprintf(" order by g.id desc limit $%d", len(args)+1)
	args = append(args, limit)
	err := m.conn.QueryRowsCtx(ctx, &list, query, args...)
	return list, err
}

// 所有成员变更先锁同一条群记录，以此串行化容量检查、邀请、退出、解散。
func lockedGroup(ctx context.Context, session sqlx.Session, groupID int64) (*ChatGroup, error) {
	var group ChatGroup
	err := session.QueryRowCtx(ctx, &group, "select "+chatGroupRows+" from chat_group where id=$1 and status=0 for update", groupID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrGroupNotFound
	}
	return &group, err
}
func membersInSession(ctx context.Context, session sqlx.Session, groupID int64) ([]*GroupMember, error) {
	list := make([]*GroupMember, 0)
	err := session.QueryRowsCtx(ctx, &list, "select "+groupMemberRows+" from group_member where group_id=$1 order by user_id limit 101", groupID)
	if err == nil && len(list) > MaxGroupMembers {
		return nil, ErrGroupFull
	}
	return list, err
}

func (m *groupStore) Members(ctx context.Context, userID, groupID int64) (*ChatGroup, []*GroupMember, error) {
	var group *ChatGroup
	var members []*GroupMember
	err := m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		group, err = lockedGroup(ctx, session, groupID)
		if err != nil {
			return err
		}
		members, err = membersInSession(ctx, session, groupID)
		if err != nil {
			return err
		}
		for _, member := range members {
			if member.UserId == userID {
				return nil
			}
		}
		return ErrGroupDenied
	})
	return group, members, err
}

func (m *groupStore) Invite(ctx context.Context, owner, groupID int64, ids []int64) error {
	return m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		group, err := lockedGroup(ctx, session, groupID)
		if err != nil {
			return err
		}
		if group.OwnerUserId != owner {
			return ErrGroupOwnerRequired
		}
		members, err := membersInSession(ctx, session, groupID)
		if err != nil {
			return err
		}
		present := make(map[int64]bool, len(members))
		for _, member := range members {
			present[member.UserId] = true
		}
		added := make([]int64, 0, len(ids))
		for _, id := range ids {
			if !present[id] {
				added = append(added, id)
				present[id] = true
			}
		}
		if len(members)+len(added) > MaxGroupMembers {
			return ErrGroupFull
		}
		sort.Slice(added, func(i, j int) bool { return added[i] < added[j] })
		model := NewGroupMemberModel(sqlx.NewSqlConnFromSession(session))
		return model.InsertBatch(ctx, groupID, added, owner)
	})
}

func (m *groupStore) Leave(ctx context.Context, userID, groupID int64) error {
	return m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		group, err := lockedGroup(ctx, session, groupID)
		if err != nil {
			return err
		}
		if group.OwnerUserId == userID {
			return ErrGroupOwnerCannotLeave
		}
		result, err := session.ExecCtx(ctx, "delete from group_member where group_id=$1 and user_id=$2", groupID, userID)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrGroupDenied
		}
		return nil
	})
}

func (m *groupStore) Dissolve(ctx context.Context, userID, groupID int64) error {
	return m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		group, err := lockedGroup(ctx, session, groupID)
		if err != nil {
			return err
		}
		if group.OwnerUserId != userID {
			return ErrGroupOwnerRequired
		}
		if _, err = session.ExecCtx(ctx, "update chat_group set status=1,updated_at=clock_timestamp() where id=$1", groupID); err != nil {
			return err
		}
		_, err = session.ExecCtx(ctx, "delete from group_member where group_id=$1", groupID)
		// Mongo消息保留；不在PostgreSQL事务中尝试跨库删除消息。
		return err
	})
}
