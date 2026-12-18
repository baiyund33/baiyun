package main

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCopyTablePreservesIDAndTimestamps(t *testing.T) {
	source, sm, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target, tm, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	sm.ExpectBegin()
	tm.ExpectBegin()
	src, _ := source.Begin()
	dst, _ := target.Begin()
	stamp := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	schema := table{"user", []string{"id", "name", "created_at"}}
	sm.ExpectQuery(regexp.QuoteMeta("select `id`,`name`,`created_at` from `user` order by `id`")).WillReturnRows(sqlmock.NewRows(schema.columns).AddRow(int64(91), []byte("测试"), stamp))
	tm.ExpectExec(regexp.QuoteMeta(`insert into "user" ("id","name","created_at") values ($1,$2,$3)`)).WithArgs(int64(91), "测试", stamp).WillReturnResult(sqlmock.NewResult(0, 1))
	sm.ExpectQuery("select count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	tm.ExpectQuery("select count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	tm.ExpectExec("select setval").WithArgs(`"user"`, int64(91), true).WillReturnResult(sqlmock.NewResult(0, 1))
	tm.ExpectExec(`analyze "user"`).WillReturnResult(sqlmock.NewResult(0, 0))
	if err = copyTable(context.Background(), src, dst, schema); err != nil {
		t.Fatal(err)
	}
	sm.ExpectRollback()
	tm.ExpectRollback()
	_ = src.Rollback()
	_ = dst.Rollback()
	if err = sm.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err = tm.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
