package logic

import (
	"sort"

	"baiyun/apps/promotion/pricing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "baiyun/apps/promotion/rpc/promotion"
)

func plan(id, price int64, items ...*pb.Coupon) *pb.Plan {
	p := &pb.Plan{AccountId: id, OriginalFen: price, PayableFen: price}
	for _, c := range items {
		d := pricing.Saving(c, p.PayableFen)
		if d == 0 {
			return nil
		}
		p.PayableFen -= d
		p.DiscountFen += d
		p.UserCouponIds = append(p.UserCouponIds, c.UserCouponId)
		p.Names = append(p.Names, c.Name)
	}
	return p
}

func quote(r *pb.QuoteRequest, price int64, items []*pb.Coupon) (*pb.QuoteResponse, error) {
	out := &pb.QuoteResponse{Best: plan(r.AccountId, price)}
	if len(r.UserCouponIds) > 0 {
		selected := map[int64]*pb.Coupon{}
		for _, c := range items {
			selected[c.UserCouponId] = c
		}
		ordered := []*pb.Coupon{}
		for _, id := range r.UserCouponIds {
			c := selected[id]
			if c == nil {
				return nil, status.Error(codes.FailedPrecondition, "选券不可用，请核对归属、有效期、分类及重复活动")
			}
			ordered = append(ordered, c)
			delete(selected, id)
		}
		out.Best = plan(r.AccountId, price, ordered...)
		if out.Best == nil {
			return nil, invalid("优惠券未达到当前价格门槛")
		}
		return out, nil
	}
	// 单商品允许最多两张不同活动券，遍历两个顺序，等额优先少用券。
	for _, c := range items {
		if p := plan(r.AccountId, price, c); p != nil {
			out.Options = append(out.Options, p)
		}
	}
	sort.SliceStable(out.Options, func(i, j int) bool { return out.Options[i].DiscountFen > out.Options[j].DiscountFen })
	if len(out.Options) == 0 {
		return out, nil
	}
	out.Best = out.Options[0]
	for _, a := range items {
		d := pricing.Saving(a, price)
		if d == 0 {
			continue
		}
		if out.Best.PayableFen == 0 {
			break
		}
		for _, b := range items {
			if a.Id != b.Id && d+pricing.Saving(b, price-d) > out.Best.DiscountFen {
				out.Best = plan(r.AccountId, price, a, b)
			}
		}
	}
	return out, nil
}
