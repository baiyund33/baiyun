package logic

import (
	"baiyun/apps/account/api/internal/types"
	pb "baiyun/apps/account/rpc/account"
)

func thread(t *pb.InquiryThread) types.Thread {
	return types.Thread{Id: t.Id, AccountId: t.AccountId, BuyerId: t.BuyerId, SellerId: t.SellerId, Title: t.Title, Preview: t.Preview, LatestId: t.LatestId, Active: t.Active, Blocked: t.Blocked}
}
