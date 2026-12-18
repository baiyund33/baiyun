package logic

import (
	"baiyun/apps/trade/api/internal/types"
	pb "baiyun/apps/trade/rpc/trade"
)

func order(v *pb.Order) *types.Order {
	return &types.Order{Id: v.Id,
		AccountId:     v.AccountId,
		BuyerId:       v.BuyerId,
		SellerId:      v.SellerId,
		Title:         v.Title,
		OriginalFen:   v.OriginalFen,
		DiscountFen:   v.DiscountFen,
		PayableFen:    v.PayableFen,
		Status:        v.Status,
		CreatedAt:     v.CreatedAt,
		ExpiresAt:     v.ExpiresAt,
		PaidAt:        v.PaidAt,
		ShippedAt:     v.ShippedAt,
		FinishedAt:    v.FinishedAt,
		ClosedAt:      v.ClosedAt,
		Reason:        v.Reason,
		UserCouponIds: append([]int64{}, v.UserCouponIds...)}
}
