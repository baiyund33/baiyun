package logic

import (
	"testing"

	"baiyun/apps/promotion/pricing"

	pb "baiyun/apps/promotion/rpc/promotion"
)

func TestSaving(t *testing.T) {
	for _, v := range []struct {
		kind                               int32
		price, threshold, value, cap, want int64
	}{
		{1, 299, 100, 30, 0, 60}, {1, 300, 100, 30, 65, 65}, {1, 100, 0, 1, 0, 0},
		{2, 109, 0, 80, 0, 21}, {2, 99999999999, 0, 1, 0, 98999999999},
		{3, 100, 0, 150, 0, 100}, {3, 0, 0, 100, 0, 0},
		{4, 99, 100, 20, 0, 0}, {4, 100, 100, 20, 0, 20}, {4, 300, 100, 20, 0, 20},
	} {
		c := &pb.Coupon{DiscountType: v.kind, ThresholdAmount: v.threshold, DiscountValue: v.value, MaxDiscountAmount: v.cap}
		if got := pricing.Saving(c, v.price); got != v.want {
			t.Errorf("%+v got %d", v, got)
		}
	}
}

func TestQuoteOrder(t *testing.T) {
	a := &pb.Coupon{Id: 1, UserCouponId: 10, DiscountType: 3, DiscountValue: 20}
	b := &pb.Coupon{Id: 2, UserCouponId: 20, DiscountType: 4, ThresholdAmount: 99, DiscountValue: 30}
	items := []*pb.Coupon{a, b}
	r := &pb.QuoteRequest{AccountId: 1}
	out, err := quote(r, 100, items)
	if err != nil || out.Best.PayableFen != 50 || out.Best.UserCouponIds[0] != 20 {
		t.Fatalf("order %v %v", out, err)
	}
	for _, ids := range [][]int64{{10, 20}, {10, 10}, {99}} {
		r.UserCouponIds = ids
		if _, err := quote(r, 100, items); err == nil {
			t.Errorf("accepted %v", ids)
		}
	}
	r.UserCouponIds = nil
	items = append(items, &pb.Coupon{Id: 3, UserCouponId: 30, DiscountType: 4, ThresholdAmount: 100, DiscountValue: 50})
	a.DiscountType = 4
	a.ThresholdAmount = 70
	out, err = quote(r, 100, items)
	if err != nil || len(out.Best.UserCouponIds) != 1 || out.Best.DiscountFen != 50 {
		t.Fatalf("tie %v %v", out, err)
	}
}

func TestIssueWindow(t *testing.T) {
	for _, r := range []*pb.IssueRequest{
		{Id: 1, IssueBeginTime: 100, IssueEndTime: 100, TermDays: 1},
		{Id: 1, IssueEndTime: 100, TermDays: 3651},
		{Id: 1, IssueEndTime: 100, TermBeginTime: 1, TermEndTime: 99},
		{Id: 1, IssueEndTime: 100, TermBeginTime: 1, TermEndTime: 100, TermDays: 2},
	} {
		if validateIssue(r) == nil {
			t.Errorf("accepted %v", r)
		}
	}
	if err := validateIssue(&pb.IssueRequest{Id: 1, IssueEndTime: 100, TermBeginTime: 1, TermEndTime: 100}); err != nil {
		t.Fatal(err)
	}
}
