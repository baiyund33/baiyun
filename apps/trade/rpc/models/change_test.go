package models

import (
	"testing"

	"baiyun/apps/trade/rpc/trade"
)

func TestDeadlineWinsAtBoundary(t *testing.T) {
	for _, v := range []struct {
		time    int64
		worker  bool
		status  int64
		changed bool
	}{
		{99, false, 2, true}, {100, false, 5, true}, {101, false, 5, true}, {99, true, 1, false}, {100, true, 5, true},
	} {
		o := &trade.Order{BuyerId: 1, SellerId: 2, ExpiresAt: 100, Status: 1}
		changed, e := transition(o, &trade.ChangeRequest{ActorId: 1, Action: "pay"}, v.time, v.worker)
		if e != nil || changed != v.changed || o.Status != v.status || o.Status == 5 && (o.PaidAt != 0 || o.Reason != "timeout") {
			t.Errorf("case %+v: order %v err %v", v, o, e)
		}
	}
}

func TestRolesAndRetries(t *testing.T) {
	o := &trade.Order{BuyerId: 1, SellerId: 2, ExpiresAt: 100, Status: 1}
	for _, v := range []struct {
		actor         int64
		action        string
		want          int64
		fail, changed bool
	}{
		{3, "pay", 1, true, false}, {2, "pay", 1, true, false}, {1, "ship", 1, true, false}, {1, "confirm", 1, true, false},
		{1, "pay", 2, false, true}, {1, "pay", 2, false, false}, {1, "cancel", 2, true, false},
		{2, "ship", 3, false, true}, {2, "ship", 3, false, false}, {2, "confirm", 3, true, false},
		{1, "confirm", 4, false, true}, {1, "pay", 4, false, false}, {1, "confirm", 4, false, false},
	} {
		changed, e := transition(o, &trade.ChangeRequest{ActorId: v.actor, Action: v.action}, 80, false)
		if (e != nil) != v.fail || changed != v.changed || o.Status != v.want {
			t.Fatalf("case %+v order %v err %v", v, o, e)
		}
	}
	if changed, e := transition(o, &trade.ChangeRequest{}, 110, true); e != nil || changed || o.Status != 4 {
		t.Fatal("completed order changed on expiry")
	}
}
