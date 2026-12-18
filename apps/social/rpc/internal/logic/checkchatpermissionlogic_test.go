package logic

import (
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/social/rpc/social"
	"context"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"regexp"
	"testing"
)

// Exercise the real model through RPC logic: exactly one SQL, including DB failure paths.
func TestChatPermissionSingleSQL(t *testing.T) {
	query := "select count(*) from friend f join friend r on r.user_id=f.friend_user_id and r.friend_user_id=f.user_id where f.user_id=$1 and f.friend_user_id in ($2)"
	for _, tc := range []struct {
		name     string
		count    int
		queryErr error
		code     codes.Code
		allowed  bool
	}{
		{name: "mutual", count: 1, allowed: true},
		{name: "missing_direction", count: 0},
		{name: "database_failure", queryErr: errors.New("private database detail"), code: codes.Internal},
		{name: "query_cancelled", queryErr: context.Canceled, code: codes.Internal},
		{name: "query_timeout", queryErr: context.DeadlineExceeded, code: codes.Internal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			expected := mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(16), int64(17))
			if tc.queryErr != nil {
				expected.WillReturnError(tc.queryErr)
			} else {
				expected.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.count))
			}
			l := NewCheckChatPermissionLogic(context.Background(), &svc.ServiceContext{FriendModel: models.NewFriendModel(sqlx.NewSqlConnFromDB(db))})
			resp, err := l.CheckChatPermission(&social.CheckChatPermissionRequest{FromUserId: 16, ToUserId: 17})
			if status.Code(err) != tc.code {
				t.Fatalf("unexpected status: %v", err)
			}
			if tc.code == codes.OK {
				if resp == nil || resp.Allowed != tc.allowed {
					t.Fatalf("unexpected permission: %v", resp)
				}
			} else {
				if resp != nil || status.Convert(err).Message() != "查询聊天权限失败" {
					t.Fatalf("failure leaked or allowed: %v %v", resp, err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestChatPermissionBothDirectionsAndValidation(t *testing.T) {
	for _, pair := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		m := &friendModelStub{relations: map[[2]int64]bool{{16, 17}: pair[0], {17, 16}: pair[1]}}
		l := NewCheckChatPermissionLogic(context.Background(), &svc.ServiceContext{FriendModel: m})
		for _, ids := range [][2]int64{{16, 17}, {17, 16}} {
			resp, err := l.CheckChatPermission(&social.CheckChatPermissionRequest{FromUserId: ids[0], ToUserId: ids[1]})
			if err != nil || resp.Allowed != (pair[0] && pair[1]) {
				t.Fatalf("directions %v: %v %v", pair, resp, err)
			}
		}
	}
	// A nil model ensures validation never reaches data access.
	l := NewCheckChatPermissionLogic(context.Background(), &svc.ServiceContext{})
	for _, req := range []*social.CheckChatPermissionRequest{nil, {}, {FromUserId: -1, ToUserId: 17}, {FromUserId: 16, ToUserId: 0}, {FromUserId: 16, ToUserId: 16}} {
		resp, err := l.CheckChatPermission(req)
		if resp != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid request reached model: %v %v", resp, err)
		}
	}
}
