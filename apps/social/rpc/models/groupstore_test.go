package models

import (
	"context"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"testing"
	"time"
)

func groupDB(t *testing.T) (GroupStore, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NewGroupStore(sqlx.NewSqlConnFromDB(db)), mock
}
func groupRow(owner int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "owner_user_id", "status", "created_at", "updated_at"}).AddRow(9, "学习群", owner, 0, time.Now(), time.Now())
}
func memberRows(ids ...int64) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"id", "group_id", "user_id", "role", "created_at"})
	for i, id := range ids {
		role := 0
		if id == 16 {
			role = 1
		}
		rows.AddRow(i+1, 9, id, role, time.Now())
	}
	return rows
}
func lockGroup(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("select .*chat_group.*for update").WithArgs(int64(9)).WillReturnRows(groupRow(16))
}

func TestGroupCreateUsesOneTransaction(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery("insert into .*chat_group.*returning id").WithArgs("学习群", int64(16), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	mock.ExpectExec("insert into .*group_member").WithArgs(int64(9), int64(16), int64(1), int64(9), int64(17), int64(0)).WillReturnResult(sqlmock.NewResult(2, 2))
	mock.ExpectQuery("select .*chat_group.*limit 1").WithArgs(int64(9)).WillReturnRows(groupRow(16))
	mock.ExpectCommit()
	result, err := store.Create(context.Background(), 16, "学习群", []int64{17})
	if err != nil || result.Id != 9 {
		t.Fatalf("%v %v", result, err)
	}
}
func TestGroupCreateMemberFailureRollsBack(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery("insert into .*chat_group.*returning id").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	mock.ExpectExec("insert into .*group_member").WillReturnError(errors.New("member failed"))
	mock.ExpectRollback()
	if _, err := store.Create(context.Background(), 16, "test", nil); err == nil {
		t.Fatal("expected rollback")
	}
}
func TestGroupMembersRejectsOutsider(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectQuery("select .*group_member").WithArgs(int64(9)).WillReturnRows(memberRows(16, 17))
	mock.ExpectRollback()
	if _, _, err := store.Members(context.Background(), 18, 9); !errors.Is(err, ErrGroupDenied) {
		t.Fatal(err)
	}
}
func TestInviteExistingMemberIsIdempotent(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectQuery("select .*group_member").WithArgs(int64(9)).WillReturnRows(memberRows(16, 17))
	mock.ExpectCommit()
	if err := store.Invite(context.Background(), 16, 9, []int64{17, 17}); err != nil {
		t.Fatal(err)
	}
}
func TestInviteLocksBeforeCapacityCheck(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	ids := []int64{16}
	for i := int64(100); len(ids) < 100; i++ {
		ids = append(ids, i)
	}
	mock.ExpectQuery("select .*group_member").WillReturnRows(memberRows(ids...))
	mock.ExpectRollback()
	if err := store.Invite(context.Background(), 16, 9, []int64{17}); !errors.Is(err, ErrGroupFull) {
		t.Fatal(err)
	}
}
func TestGroupOwnerCannotLeave(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectRollback()
	if err := store.Leave(context.Background(), 16, 9); !errors.Is(err, ErrGroupOwnerCannotLeave) {
		t.Fatal(err)
	}
}
func TestGroupLeaveChecksAffectedRows(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectExec("delete from group_member").WithArgs(int64(9), int64(17)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	if err := store.Leave(context.Background(), 17, 9); !errors.Is(err, ErrGroupDenied) {
		t.Fatal(err)
	}
}
func TestDissolveRequiresOwner(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectRollback()
	if err := store.Dissolve(context.Background(), 17, 9); !errors.Is(err, ErrGroupOwnerRequired) {
		t.Fatal(err)
	}
}
func TestDissolveRollsBackStatusIfDeleteFails(t *testing.T) {
	store, mock := groupDB(t)
	mock.ExpectBegin()
	lockGroup(mock)
	mock.ExpectExec("update chat_group set status=1").WithArgs(int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("delete from group_member").WithArgs(int64(9)).WillReturnError(errors.New("delete failed"))
	mock.ExpectRollback()
	if err := store.Dissolve(context.Background(), 16, 9); err == nil {
		t.Fatal("expected rollback")
	}
}
