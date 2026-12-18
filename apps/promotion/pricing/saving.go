package pricing

import pb "baiyun/apps/promotion/rpc/promotion"

// 按当前剩余价重新核对门槛。每满减的面额不大于门槛，乘积不会超过商品价。
func Saving(c *pb.Coupon, price int64) int64 {
	if price <= 0 || price < c.ThresholdAmount {
		return 0
	}
	var amount int64
	switch c.DiscountType {
	case 1:
		if c.ThresholdAmount <= 0 {
			return 0
		}
		amount = price / c.ThresholdAmount * c.DiscountValue
	case 2:
		amount = price * (100 - c.DiscountValue) / 100
	case 3, 4:
		amount = c.DiscountValue
	default:
		return 0
	}
	if c.MaxDiscountAmount > 0 {
		amount = min(amount, c.MaxDiscountAmount)
	}
	return max(0, min(price, amount))
}
