package models

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestFindFollowerIDsAfterQueryAndValidation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	model := NewFriendModel(sqlx.NewSqlConnFromDB(db))

	rows := sqlmock.NewRows([]string{"user_id"}).AddRow(int64(11)).AddRow(int64(17))
	mock.ExpectQuery(regexp.QuoteMeta(
		"select user_id from friend where friend_user_id = $1 and user_id > $2 order by user_id asc limit $3",
	)).WithArgs(int64(18), int64(10), int64(200)).WillReturnRows(rows)

	ids, err := model.FindFollowerIDsAfter(context.Background(), 18, 10, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 11 || ids[1] != 17 {
		t.Fatalf("unexpected follower ids: %v", ids)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}

	// 非法参数拦截，不发 SQL。
	for _, tc := range [][3]int64{{0, 0, 10}, {18, -1, 10}, {18, 0, 0}, {18, 0, 1001}} {
		if _, err := model.FindFollowerIDsAfter(context.Background(), tc[0], tc[1], tc[2]); err == nil {
			t.Fatalf("expected validation error for %v", tc)
		}
	}
}
