package models

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/trade/rpc/trade"
)

// 一次只能前进一步。已成功的动作重试返回最新状态，不再生成通知。
func transition(o *trade.Order, r *trade.ChangeRequest, t int64, worker bool) (bool, error) {
	if worker {
		if o.Status != 1 || t < o.ExpiresAt {
			return false, nil
		}
	} else {
		if r.ActorId != o.BuyerId && r.ActorId != o.SellerId {
			return false, sql.ErrNoRows
		}
		if r.Action != "pay" && r.Action != "ship" && r.Action != "confirm" && r.Action != "cancel" {
			return false, status.Error(codes.InvalidArgument, "无效订单操作")
		}
		if (r.Action == "ship") != (r.ActorId == o.SellerId) {
			return false, status.Error(codes.PermissionDenied, "无权执行此操作")
		}
	}
	if o.Status == 1 && t >= o.ExpiresAt {
		o.Status = 5
		o.ClosedAt = t
		o.Reason = "timeout"
		return true, nil
	}
	switch r.Action {
	case "cancel":
		if o.Reason == "cancel" {
			return false, nil
		}
		if o.Status == 1 {
			o.Status = 5
			o.Reason = "cancel"
			o.ClosedAt = t
			return true, nil
		}
	case "pay":
		if o.PaidAt > 0 {
			return false, nil
		}
		if o.Status == 1 {
			o.Status = 2
			o.PaidAt = t
			return true, nil
		}
	case "ship":
		if o.ShippedAt > 0 {
			return false, nil
		}
		if o.Status == 2 {
			o.Status = 3
			o.ShippedAt = t
			return true, nil
		}
	case "confirm":
		if o.FinishedAt > 0 {
			return false, nil
		}
		if o.Status == 3 {
			o.Status = 4
			o.FinishedAt = t
			return true, nil
		}
	}
	return false, conflict("订单状态已变化，请刷新")
}

func (s *Store) Change(ctx context.Context, r *trade.ChangeRequest) (*trade.Order, error) {
	o, e := s.change(ctx, r, false)
	if e == nil && o.SellerId == r.ActorId {
		o.UserCouponIds = nil
	}
	return o, e
}

func (s *Store) change(ctx context.Context, r *trade.ChangeRequest, worker bool) (*trade.Order, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	o, e := scan(tx.QueryRowContext(ctx, "SELECT "+fields+" FROM trade_order o WHERE o.id=$1 AND ($3 OR o.buyer_id=$2 OR o.seller_id=$2) FOR UPDATE", r.Id, r.ActorId, worker))
	if e != nil {
		return nil, e
	}
	t, e := now(ctx, tx)
	if e != nil {
		return nil, e
	}
	changed, e := transition(o, r, t, worker)
	if e != nil || !changed {
		return o, e
	}
	if o.Status == 2 || o.Status == 5 {
		state := 1
		var used any
		if o.Status == 2 {
			state = 2
			used = t
		}
		if e = exact(ctx, tx, 1, "UPDATE market_account SET status=$1,reserved_order_id=NULL,updated_at=now() WHERE id=$2 AND reserved_order_id=$3 AND status=0", state, o.AccountId, o.Id); e != nil {
			return nil, e
		}
		if e = exact(ctx, tx, len(o.UserCouponIds), `UPDATE promotion_user_coupon SET locked_order_id=NULL,used_at=$1
 WHERE id=ANY($2::bigint[]) AND locked_order_id=$3 AND user_id=$4 AND used_at IS NULL`, used, o.UserCouponIds, o.Id, o.BuyerId); e != nil {
			return nil, e
		}
	}
	if e = exact(ctx, tx, 1, `UPDATE trade_order SET status=$2,paid_at=$3,shipped_at=$4,finished_at=$5,closed_at=$6,reason=$7 WHERE id=$1`,
		o.Id, o.Status, o.PaidAt, o.ShippedAt, o.FinishedAt, o.ClosedAt, o.Reason); e != nil {
		return nil, e
	}
	out, e := commit(ctx, tx, o, t)
	if e == nil && !worker && o.Reason == "timeout" {
		return nil, conflict("订单已超时关闭")
	}
	return out, e
}

// 服务重启也会扫到停机期间到期的订单，最终状态在取得订单行锁后重新核对。
func (s *Store) expire(ctx context.Context) error {
	rows, e := s.DB.QueryContext(ctx, "SELECT id FROM trade_order WHERE status=1 AND expires_at<=floor(extract(epoch from statement_timestamp())) ORDER BY expires_at LIMIT 100")
	if e != nil {
		return e
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			return e
		}
		ids = append(ids, id)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var failure error
	for _, id := range ids {
		if _, e = s.change(ctx, &trade.ChangeRequest{Id: id}, true); e != nil && !errors.Is(e, sql.ErrNoRows) {
			failure = e
		}
	}
	return failure
}

func (s *Store) StartExpiry() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			run, stop := context.WithTimeout(ctx, 5*time.Second)
			e := s.expire(run)
			stop()
			if e != nil && ctx.Err() == nil {
				logx.Error("交易超时扫描失败，请检查数据库与锁定记录")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
