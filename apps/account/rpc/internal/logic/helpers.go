package logic

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"
	"baiyun/apps/user/rpc/userclient"
)

func invalid() error {
	return status.Error(codes.InvalidArgument, "请检查商品参数、价格、图片和亮点")
}

func dbError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return status.Error(codes.NotFound, "商品不存在或不可操作")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "商品服务超时")
	}
	return status.Error(codes.Internal, "商品存储失败")
}

func result(id int64, err error) (*account.CreateAccountResponse, error) {
	if err != nil {
		return nil, dbError(err)
	}
	return &account.CreateAccountResponse{Id: id}, nil
}

func validText(v string, max int) bool {
	return !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= max
}

func validate(a *account.CreateAccountRequest) error {
	if a == nil || a.SellerId <= 0 || a.PriceFen <= 0 || a.PriceFen > 99999999999 || len(a.Brights) < 1 || len(a.Brights) > 6 || len(a.Screenshots) > 9 {
		return invalid()
	}
	a.GameCategory = strings.TrimSpace(a.GameCategory)
	a.AccountDesc = strings.TrimSpace(a.AccountDesc)
	if a.GameCategory == "" || a.AccountDesc == "" || !validText(a.GameCategory, 64) || !validText(a.AccountDesc, 2000) {
		return invalid()
	}
	for i, v := range a.Brights {
		v = strings.TrimSpace(v)
		if v == "" || !validText(v, 100) {
			return invalid()
		}
		a.Brights[i] = v
	}
	for _, v := range a.Screenshots {
		u, e := url.Parse(v)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(v) > 2048 {
			return invalid()
		}
	}
	return nil
}

func checkUser(ctx context.Context, s *svc.ServiceContext, id int64) error {
	if id <= 0 {
		return invalid()
	}
	u, err := s.Users.GetUser(ctx, &userclient.GetUserRequest{Id: id})
	if status.Code(err) == codes.NotFound {
		return status.Error(codes.NotFound, "用户不存在")
	}
	if err != nil || u.GetId() != id {
		return status.Error(codes.Unavailable, "无法核实用户")
	}
	return nil
}

func write(ctx context.Context, s *svc.ServiceContext, id int64, a *account.CreateAccountRequest, state int32) (*account.CreateAccountResponse, error) {
	if err := validate(a); err != nil {
		return nil, err
	}
	if err := checkUser(ctx, s, a.SellerId); err != nil {
		return nil, err
	}
	return result(s.Store.Write(ctx, id, a, state))
}

func sellers(ctx context.Context, s *svc.ServiceContext, list []*account.AccountInfo) error {
	if len(list) == 0 {
		return nil
	}
	names := map[int64]string{}
	ids := []int64{}
	for _, a := range list {
		if _, ok := names[a.SellerId]; !ok {
			names[a.SellerId] = "已注销用户"
			ids = append(ids, a.SellerId)
		}
	}
	users, err := s.Users.GetUsers(ctx, &userclient.GetUsersRequest{Ids: ids})
	if err != nil {
		return status.Error(codes.Unavailable, "卖家信息暂不可用")
	}
	for _, u := range users.Users {
		names[u.Id] = u.Name
	}
	for _, a := range list {
		a.SellerName = names[a.SellerId]
	}
	return nil
}

func validQuery(q *account.ListAccountsRequest) bool {
	if q.PageNo < 1 || q.PageSize < 1 || q.PageSize > 100 || q.OwnerId < 0 || q.SavedBy < 0 || (q.OwnerId > 0 && q.SavedBy > 0) || q.MinFen < 0 || (q.MaxFen != nil && q.GetMaxFen() < q.MinFen) || !validText(q.Keyword, 200) || !validText(q.GameCategory, 64) {
		return false
	}
	switch q.SortBy {
	case "", "price", "updateTime", "update_time", "create_time", "isAD":
		return true
	}
	return false
}
