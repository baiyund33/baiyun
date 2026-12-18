package models

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/promotion/pricing"
	pb "baiyun/apps/promotion/rpc/promotion"
	"baiyun/apps/trade/rpc/trade"
)

const clock = "floor(extract(epoch from clock_timestamp()))::bigint"

func conflict(msg string) error { return status.Error(codes.FailedPrecondition, msg) }

func now(ctx context.Context, tx *sql.Tx) (int64, error) {
	var t int64
	e := tx.QueryRowContext(ctx, "SELECT "+clock).Scan(&t)
	return t, e
}

// 保持锁定顺序与折扣顺序独立，避免反向选券导致死锁。
func (s *Store) price(ctx context.Context, tx *sql.Tx, o *trade.Order, category string) error {
	rows, e := tx.QueryContext(ctx, `SELECT u.id,c.id,c.discount_type,c.threshold_amount,c.discount_value,c.max_discount_amount,u.valid_from,u.valid_until
 FROM promotion_user_coupon u JOIN promotion_coupon c ON c.id=u.coupon_id
 WHERE u.id=ANY($1::bigint[]) AND u.user_id=$2 AND u.used_at IS NULL AND u.locked_order_id IS NULL
 AND (c.scopes='[]'::jsonb OR c.scopes ? $3::text)
 ORDER BY u.id FOR UPDATE OF u`, o.UserCouponIds, o.BuyerId, category)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := map[int64]*pb.Coupon{}
	for rows.Next() {
		c := new(pb.Coupon)
		if e = rows.Scan(&c.UserCouponId, &c.Id, &c.DiscountType, &c.ThresholdAmount, &c.DiscountValue, &c.MaxDiscountAmount, &c.ValidFrom, &c.ValidUntil); e != nil {
			return e
		}
		items[c.UserCouponId] = c
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if o.CreatedAt, e = now(ctx, tx); e != nil {
		return e
	}
	o.ExpiresAt = o.CreatedAt + s.PaySeconds
	o.PayableFen = o.OriginalFen
	seen := map[int64]bool{}
	for _, id := range o.UserCouponIds {
		c := items[id]
		if c == nil || seen[c.Id] || c.ValidFrom > o.CreatedAt || c.ValidUntil <= o.CreatedAt {
			return conflict("所选优惠券不可用或活动重复")
		}
		seen[c.Id] = true
		d := pricing.Saving(c, o.PayableFen)
		if d <= 0 {
			return conflict("未达用券门槛")
		}
		o.ExpiresAt = min(o.ExpiresAt, c.ValidUntil)
		o.PayableFen -= d
	}
	o.DiscountFen = o.OriginalFen - o.PayableFen
	return nil
}

func exact(ctx context.Context, tx *sql.Tx, n int, query string, args ...any) error {
	res, e := tx.ExecContext(ctx, query, args...)
	if e != nil {
		return e
	}
	count, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if count != int64(n) {
		return conflict("商品或券状态已变化")
	}
	return nil
}

// 事件与订单同事务提交，NOTIFY 只传事件 ID，掉线后按订单参与人查历史。
func commit(ctx context.Context, tx *sql.Tx, o *trade.Order, t int64) (*trade.Order, error) {
	_, e := tx.ExecContext(ctx, `WITH event AS (INSERT INTO trade_notice(order_id,status,reason,created_at)
 VALUES($1,$2,$3,$4) RETURNING id) SELECT pg_notify('baiyun_trade',id::text) FROM event`, o.Id, o.Status, o.Reason, t)
	if e != nil {
		return nil, e
	}
	return o, tx.Commit()
}

func (s *Store) Create(ctx context.Context, r *trade.CreateRequest) (*trade.Order, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	// 同一买家的请求串行检查幂等键。已有订单只读，避免与付款的行锁形成环路。
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", r.ActorId); e != nil {
		return nil, e
	}
	prior, e := scan(tx.QueryRowContext(ctx, "SELECT "+fields+" FROM trade_order o WHERE buyer_id=$1 AND request_id=$2", r.ActorId, r.RequestId))
	if e == nil {
		if prior.AccountId != r.AccountId || prior.PayableFen != r.ExpectedFen || prior.OriginalFen != r.OriginalFen || !slices.Equal(prior.UserCouponIds, r.UserCouponIds) {
			return nil, conflict("请求编号已用于其他订单")
		}
		return prior, nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	o := &trade.Order{AccountId: r.AccountId, BuyerId: r.ActorId, Status: 1, UserCouponIds: append([]int64{}, r.UserCouponIds...)}
	var category string
	e = tx.QueryRowContext(ctx, `SELECT seller_id,left(account_desc,120),price_fen,game_category FROM market_account
 WHERE id=$1 AND status=1 AND deleted_at IS NULL AND reserved_order_id IS NULL FOR UPDATE`, r.AccountId).Scan(&o.SellerId, &o.Title, &o.OriginalFen, &category)
	if e != nil {
		return nil, e
	}
	if o.SellerId == r.ActorId {
		return nil, conflict("不能购买自己的商品")
	}
	if e = s.price(ctx, tx, o, category); e != nil {
		return nil, e
	}
	if o.OriginalFen != r.OriginalFen || o.PayableFen != r.ExpectedFen {
		return nil, conflict("价格已变化，请重新试算")
	}
	e = tx.QueryRowContext(ctx, `INSERT INTO trade_order(buyer_id,seller_id,account_id,request_id,title,original_fen,payable_fen,coupon_ids,created_at,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, o.BuyerId, o.SellerId, o.AccountId, r.RequestId, o.Title, o.OriginalFen, o.PayableFen, o.UserCouponIds, o.CreatedAt, o.ExpiresAt).Scan(&o.Id)
	if e != nil {
		return nil, e
	}
	if e = exact(ctx, tx, 1, "UPDATE market_account SET status=0,reserved_order_id=$1 WHERE id=$2", o.Id, o.AccountId); e != nil {
		return nil, e
	}
	if e = exact(ctx, tx, len(o.UserCouponIds), "UPDATE promotion_user_coupon SET locked_order_id=$1 WHERE id=ANY($2::bigint[])", o.Id, o.UserCouponIds); e != nil {
		return nil, e
	}
	return commit(ctx, tx, o, o.CreatedAt)
}
