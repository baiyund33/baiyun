package logic

import (
	"context"
	"testing"

	"baiyun/apps/account/api/internal/types"
)

func TestPrice(t *testing.T) {
	for v, want := range map[string]int64{"0": 0, "0.01": 1, "12.3": 1230, "199.99": 19999, "999999999.99": 99999999999} {
		got, e := fen(v)
		if e != nil || got != want {
			t.Fatalf("%s: %d %v", v, got, e)
		}
	}
	for _, v := range []string{"", "0.001", "-1", "1e2", "NaN", "1000000000", "1.0000000000000001"} {
		if _, e := fen(v); e == nil {
			t.Errorf("accepted %s", v)
		}
	}
}

func TestIdentity(t *testing.T) {
	req := &types.PublishReq{Price: "0.29", GameScreenshot: "https://example.org/a,https://example.org/b"}
	if _, e := input(context.Background(), req); e == nil {
		t.Fatal("missing user")
	}
	ctx := context.WithValue(context.Background(), "userId", "15")
	a, e := input(ctx, req)
	if e != nil || a.SellerId != 15 || a.PriceFen != 29 || len(a.Screenshots) != 2 {
		t.Fatal("identity or amounts invalid")
	}
}
