package logic

import (
	"context"
	"database/sql"
	"errors"
	"regexp"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"
	"baiyun/apps/user/rpc/userclient"
)

var requestKey = regexp.MustCompile("^[a-zA-Z0-9_-]{8,64}$")

func auth(ctx context.Context, s *svc.ServiceContext, id int64) error {
	if id <= 0 {
		return status.Error(codes.Unauthenticated, "请登录")
	}
	u, e := s.Users.GetUser(ctx, &userclient.GetUserRequest{Id: id})
	if status.Code(e) == codes.NotFound {
		return status.Error(codes.Unauthenticated, "用户不存在")
	}
	if e != nil || u.GetId() != id {
		return status.Error(codes.Unavailable, "用户服务不可用")
	}
	return nil
}

func valid(q *trade.Query) bool {
	return q.Before >= 0 && q.Id >= 0 && (q.Role == "" || q.Role == "buyer" || q.Role == "seller")
}

func invalid() error { return status.Error(codes.InvalidArgument, "订单参数无效") }

func result[T any](v T, e error) (T, error) {
	if errors.Is(e, sql.ErrNoRows) {
		return v, status.Error(codes.NotFound, "订单或商品不可用")
	}
	if e != nil && status.Code(e) == codes.Unknown {
		return v, status.Error(codes.Internal, "交易处理失败")
	}
	return v, e
}
