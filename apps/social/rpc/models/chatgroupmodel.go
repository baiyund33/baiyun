package models

import "github.com/zeromicro/go-zero/core/stores/sqlx"

var _ ChatGroupModel = (*customChatGroupModel)(nil)

type (
	// ChatGroupModel is an interface to be customized, add more methods here,
	// and implement the added methods in customChatGroupModel.
	ChatGroupModel interface {
		chatGroupModel
		withSession(session sqlx.Session) ChatGroupModel
	}

	customChatGroupModel struct {
		*defaultChatGroupModel
	}
)

// NewChatGroupModel returns a model for the database table.
func NewChatGroupModel(conn sqlx.SqlConn) ChatGroupModel {
	return &customChatGroupModel{
		defaultChatGroupModel: newChatGroupModel(conn),
	}
}

func (m *customChatGroupModel) withSession(session sqlx.Session) ChatGroupModel {
	return NewChatGroupModel(sqlx.NewSqlConnFromSession(session))
}
