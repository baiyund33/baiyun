package models

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"testing"
)

func TestBatchMutualFriendCheck(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	model := NewFriendModel(sqlx.NewSqlConnFromDB(db))
	if allowed, err := model.AreMutualFriends(context.Background(), 16, nil); err != nil || !allowed {
		t.Fatal(err)
	}
	for _, count := range []int64{2, 1} {
		mock.ExpectQuery("select count.*from friend f join friend r").WithArgs(int64(16), int64(17), int64(18)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
		allowed, err := model.AreMutualFriends(context.Background(), 16, []int64{17, 18})
		if err != nil || allowed != (count == 2) {
			t.Fatalf("%v %v", allowed, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
