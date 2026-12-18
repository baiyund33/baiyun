package logic

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"
	pb "baiyun/apps/promotion/rpc/promotion"
	"baiyun/pkg/ctxdata"
)

func actor(ctx context.Context) (int64, error) { return ctxdata.GetUserID(ctx) }

func result(v *pb.Result, e error) (*types.Result, error) {
	if e != nil {
		return nil, e
	}
	return &types.Result{Id: v.Id}, nil
}

func draft(id int64, v *types.Draft) *pb.Coupon {
	return &pb.Coupon{Id: id,
		Name:              v.Name,
		DiscountType:      v.DiscountType,
		ThresholdAmount:   v.ThresholdAmount,
		DiscountValue:     v.DiscountValue,
		MaxDiscountAmount: v.MaxDiscountAmount,
		TotalNum:          v.TotalNum,
		UserLimit:         v.UserLimit,
		ObtainWay:         v.ObtainWay,
		Scopes:            append([]string{}, v.Scopes...),
	}
}

func page(ctx context.Context, s *svc.ServiceContext, q *types.PageReq, view string) (*types.CouponPage, error) {
	id, e := actor(ctx)
	if e != nil {
		return nil, e
	}
	v, e := s.Promotion.ListCoupons(ctx, &pb.PageRequest{ActorId: id, View: view, CouponId: q.CouponId, PageNo: q.PageNo, PageSize: q.PageSize})
	if e != nil {
		return nil, e
	}
	out := &types.CouponPage{Admin: v.Admin, Total: v.Total, List: make([]types.Coupon, 0, len(v.List))}
	for _, c := range v.List {
		out.List = append(out.List, types.Coupon{
			Id:                c.Id,
			Name:              c.Name,
			DiscountType:      c.DiscountType,
			ThresholdAmount:   c.ThresholdAmount,
			DiscountValue:     c.DiscountValue,
			MaxDiscountAmount: c.MaxDiscountAmount,
			TotalNum:          c.TotalNum,
			UserLimit:         c.UserLimit,
			ObtainWay:         c.ObtainWay,
			Scopes:            append([]string{}, c.Scopes...),
			IssueBeginTime:    c.IssueBeginTime,
			IssueEndTime:      c.IssueEndTime,
			TermDays:          c.TermDays,
			TermBeginTime:     c.TermBeginTime,
			TermEndTime:       c.TermEndTime,
			Status:            c.Status,
			IssueNum:          c.IssueNum,
			Claimed:           c.Claimed,
			UserCouponId:      c.UserCouponId,
			ValidFrom:         c.ValidFrom,
			ValidUntil:        c.ValidUntil,
			UseStatus:         c.UseStatus,
		})
	}
	return out, nil
}

// API 只把验证过的活动和序号发往可信 RPC，明文码不进入路径、RPC 请求或数据库。
func signCode(key []byte, id int64, serial int32) string {
	prefix := strconv.FormatInt(id, 36) + "-" + strconv.FormatInt(int64(serial), 36)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("baiyun-promotion-v1:" + prefix))
	sig := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil)[:16])
	return strings.ToUpper(prefix + "-" + sig)
}

func parseCode(key []byte, raw string) (int64, int32, error) {
	bad := status.Error(codes.InvalidArgument, "兑换码无效")
	v := strings.ToUpper(strings.TrimSpace(raw))
	if len(v) > 64 {
		return 0, 0, bad
	}
	parts := strings.Split(v, "-")
	if len(parts) != 3 {
		return 0, 0, bad
	}
	id, e := strconv.ParseInt(parts[0], 36, 64)
	if e != nil || id < 1 {
		return 0, 0, bad
	}
	serial, e := strconv.ParseInt(parts[1], 36, 32)
	if e != nil || serial < 1 || !hmac.Equal([]byte(v), []byte(signCode(key, id, int32(serial)))) {
		return 0, 0, bad
	}
	return id, int32(serial), nil
}

func redeem(ctx context.Context, s *svc.ServiceContext, raw string, check bool) (*types.Result, error) {
	uid, e := actor(ctx)
	if e != nil {
		return nil, e
	}
	id, serial, e := parseCode(s.CodeKey, raw)
	if e != nil {
		return nil, e
	}
	return result(s.Promotion.Claim(ctx, &pb.ClaimRequest{ActorId: uid, CouponId: id, Serial: serial, CheckOnly: check}))
}

func plan(v *pb.Plan) types.Plan {
	return types.Plan{
		AccountId:     v.AccountId,
		OriginalFen:   v.OriginalFen,
		DiscountFen:   v.DiscountFen,
		PayableFen:    v.PayableFen,
		UserCouponIds: append([]int64{}, v.UserCouponIds...),
		Names:         append([]string{}, v.Names...),
	}
}

func preview(ctx context.Context, s *svc.ServiceContext, r *types.QuoteReq, manual bool) (*types.QuoteResp, error) {
	uid, e := actor(ctx)
	if e != nil {
		return nil, e
	}
	if manual != (len(r.UserCouponIds) > 0) {
		return nil, status.Error(codes.InvalidArgument, "请检查选择的用户券")
	}
	v, e := s.Promotion.Quote(ctx, &pb.QuoteRequest{ActorId: uid, AccountId: r.AccountId, UserCouponIds: r.UserCouponIds})
	if e != nil {
		return nil, e
	}
	resp := &types.QuoteResp{Best: plan(v.Best), Options: []types.Plan{}}
	for _, p := range v.Options {
		resp.Options = append(resp.Options, plan(p))
	}
	return resp, nil
}
