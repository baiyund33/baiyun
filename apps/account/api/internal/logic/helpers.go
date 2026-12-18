package logic

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"
	pb "baiyun/apps/account/rpc/account"
)

func viewer(ctx context.Context) (int64, error) {
	raw, _ := ctx.Value("userId").(string)
	id, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || id <= 0 {
		return 0, status.Error(codes.Unauthenticated, "请先登录")
	}
	return id, nil
}

var amount = regexp.MustCompile(`^[0-9]{1,9}([.][0-9]{1,2})?$`)

func fen(v string) (int64, error) {
	if !amount.MatchString(v) {
		return 0, status.Error(codes.InvalidArgument, "金额须为非负数字，最多两位小数")
	}
	whole, frac, _ := strings.Cut(v, ".")
	return strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
}

func input(ctx context.Context, r *types.PublishReq) (*pb.CreateAccountRequest, error) {
	id, e := viewer(ctx)
	if e != nil {
		return nil, e
	}
	price, e := fen(r.Price)
	if e != nil {
		return nil, e
	}
	images := r.Screenshots
	if len(images) == 0 && r.GameScreenshot != "" {
		images = strings.Split(r.GameScreenshot, ",")
	}
	return &pb.CreateAccountRequest{SellerId: id, GameCategory: r.GameCategory, AccountDesc: r.AccountDesc, PriceFen: price, Screenshots: images, Brights: r.Brights}, nil
}

func item(a *pb.AccountInfo) types.Item {
	var b [6]string
	copy(b[:], a.Brights)
	var cover string
	if len(a.Screenshots) > 0 {
		cover = a.Screenshots[0]
	}
	return types.Item{Id: a.Id, SellerId: a.SellerId, CreateUserInfo: a.SellerName, GameCategory: a.GameCategory, AccountDesc: a.AccountDesc,
		Price: float64(a.PriceFen) / 100, Screenshots: append([]string{}, a.Screenshots...), GameScreenshot: cover, Brights: a.Brights,
		FirstBright: b[0], SecondBright: b[1], ThirdBright: b[2], FourthBright: b[3], FifthBright: b[4], SixthBright: b[5],
		Status: a.Status, CollectNum: a.CollectNum, UpdateTime: time.Unix(a.UpdatedAtUnix, 0).UTC().Format(time.RFC3339)}
}

func result(v *pb.CreateAccountResponse, e error) (*types.Result, error) {
	if e != nil {
		return nil, e
	}
	return &types.Result{Id: v.Id}, nil
}

func list(ctx context.Context, s *svc.ServiceContext, r *types.Query, owner, saved int64) (*types.Page, error) {
	q := &pb.ListAccountsRequest{PageNo: r.PageNo, PageSize: r.PageSize, GameCategory: strings.TrimSpace(r.GameCategory), Keyword: strings.TrimSpace(r.AccountDesc), SortBy: r.SortBy, Ascending: r.IsAsc, OwnerId: owner, SavedBy: saved}
	if r.BeginPrice != "" {
		n, e := fen(r.BeginPrice)
		if e != nil {
			return nil, e
		}
		q.MinFen = n
	}
	if r.EndPrice != "" {
		n, e := fen(r.EndPrice)
		if e != nil {
			return nil, e
		}
		q.MaxFen = &n
	}
	v, e := s.Account.ListAccounts(ctx, q)
	if e != nil {
		return nil, e
	}
	size := int64(q.PageSize)
	page := &types.Page{Total: v.Total, Pages: (v.Total + size - 1) / size, List: make([]types.Item, 0, len(v.List))}
	for _, a := range v.List {
		page.List = append(page.List, item(a))
	}
	return page, nil
}

func savedIDs(raw string) ([]int64, error) {
	ids := []int64{}
	for _, v := range strings.Split(raw, ",") {
		id, e := strconv.ParseInt(v, 10, 64)
		if e != nil || id <= 0 || len(ids) >= 100 {
			return nil, status.Error(codes.InvalidArgument, "商品 ID 列表无效")
		}
		ids = append(ids, id)
	}
	return ids, nil
}
