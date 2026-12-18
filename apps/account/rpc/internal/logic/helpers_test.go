package logic

import (
	"testing"

	"baiyun/apps/account/rpc/account"
)

func TestValidate(t *testing.T) {
	a := &account.CreateAccountRequest{SellerId: 1, PriceFen: 1, GameCategory: " RPG ", AccountDesc: "勇士", Brights: []string{" 飞行 "}}
	if err := validate(a); err != nil || a.Brights[0] != "飞行" || a.GameCategory != "RPG" {
		t.Fatal("invalid normalization")
	}
	for _, url := range []string{"http://example.org/a", "https://me:secret@example.org", "https:///a", "javascript:alert(0)"} {
		a.Screenshots = []string{url}
		if validate(a) == nil {
			t.Errorf("accepted %s", url)
		}
	}
	a.Screenshots = nil
	a.Brights = []string{"  "}
	if validate(a) == nil {
		t.Fatal("empty bright")
	}
}

func TestListScope(t *testing.T) {
	q := &account.ListAccountsRequest{PageNo: 1, PageSize: 100, OwnerId: 1}
	if !validQuery(q) {
		t.Fatal("invalid owner query")
	}
	q.SavedBy = 2
	if validQuery(q) {
		t.Fatal("mixed scope")
	}
	q.OwnerId = 0
	q.SortBy = "price desc"
	if validQuery(q) {
		t.Fatal("invalid sort")
	}
	q.SortBy = "price"
	q.PageSize = 101
	if validQuery(q) {
		t.Fatal("exceeds getusers limit")
	}
}
