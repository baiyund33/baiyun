package models

import (
	"baiyun/pkg/pgstore"
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestPostgresUserReturningAndDynamicParameters(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	model := NewUserModel(sqlx.NewSqlConnFromDB(db))
	ctx := context.Background()
	mock.ExpectQuery(regexp.QuoteMeta(`insert into "user" (name,phone,password_hash) values ($1,$2,$3) on conflict (phone) do nothing returning id`)).WithArgs("name", "phone", "hash").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	if id, err := model.Insert(ctx, &User{Name: "name", Phone: "phone", PasswordHash: "hash"}); err != nil || id != 42 {
		t.Fatalf("%d %v", id, err)
	}
	mock.ExpectExec(regexp.QuoteMeta(`update "user" set phone = $1, updated_at=clock_timestamp() where id = $2`)).WithArgs("new", int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err = model.UpdateFields(ctx, 42, "", "new"); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(regexp.QuoteMeta(`update "user" set name = $1, phone = $2, updated_at=clock_timestamp() where id = $3`)).WithArgs("new-name", "new-phone", int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err = model.UpdateFields(ctx, 42, "new-name", "new-phone"); err != nil {
		t.Fatal(err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// 大量预期冲突后仍应执行新注册；同时确认只处理空返回行，真实故障原样传播。
func TestPostgresDuplicateRegistrationDoesNotTripBreaker(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	model := NewUserModel(sqlx.NewSqlConnFromDB(db))
	query := regexp.QuoteMeta(`insert into "user" (name,phone,password_hash) values ($1,$2,$3) on conflict (phone) do nothing returning id`)
	data := &User{Name: "existing", Phone: "existing", PasswordHash: "hash"}
	for i := 0; i < 100; i++ {
		mock.ExpectQuery(query).WithArgs(data.Name, data.Phone, data.PasswordHash).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		id, err := model.Insert(context.Background(), data)
		if id != 0 || !pgstore.IsUniqueViolation(err) {
			t.Fatalf("duplicate %d: %d %v", i, id, err)
		}
	}
	mock.ExpectQuery(query).WithArgs(data.Name, data.Phone, data.PasswordHash).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(999))
	if id, err := model.Insert(context.Background(), data); id != 999 || err != nil {
		t.Fatalf("insert after duplicates: %d %v", id, err)
	}
	failure := errors.New("database unavailable")
	mock.ExpectQuery(query).WithArgs(data.Name, data.Phone, data.PasswordHash).WillReturnError(failure)
	if _, err := model.Insert(context.Background(), data); !errors.Is(err, failure) {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
