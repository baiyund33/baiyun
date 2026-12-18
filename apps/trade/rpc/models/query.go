package models

import (
	"context"
	"database/sql"
	"encoding/json"

	"baiyun/apps/trade/rpc/trade"
)

type Store struct {
	DB         *sql.DB
	PaySeconds int64
}

const fields = `o.id,o.account_id,o.buyer_id,o.seller_id,o.title,o.original_fen,o.payable_fen,o.status,o.created_at,o.expires_at,o.paid_at,o.shipped_at,o.finished_at,o.closed_at,o.reason,array_to_json(o.coupon_ids)`
const filter = ` WHERE (($1=o.buyer_id AND $2::text<>'seller') OR ($1=o.seller_id AND $2::text<>'buyer'))
 AND ($3::bigint=0 OR o.id=$3) `

func scan(row interface{ Scan(...any) error }) (*trade.Order, error) {
	v := new(trade.Order)
	var raw []byte
	e := row.Scan(&v.Id, &v.AccountId, &v.BuyerId, &v.SellerId, &v.Title, &v.OriginalFen, &v.PayableFen, &v.Status, &v.CreatedAt, &v.ExpiresAt, &v.PaidAt, &v.ShippedAt, &v.FinishedAt, &v.ClosedAt, &v.Reason, &raw)
	if e != nil {
		return nil, e
	}
	v.DiscountFen = v.OriginalFen - v.PayableFen
	return v, json.Unmarshal(raw, &v.UserCouponIds)
}

func (s *Store) Orders(ctx context.Context, q *trade.Query) (*trade.OrderPage, error) {
	rows, e := s.DB.QueryContext(ctx, "SELECT "+fields+" FROM trade_order o"+filter+" AND ($4::bigint=0 OR o.id<$4) ORDER BY o.id DESC LIMIT 30", q.ActorId, q.Role, q.Id, q.Before)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := new(trade.OrderPage)
	for rows.Next() {
		v, e := scan(rows)
		if e != nil {
			return nil, e
		}
		if q.ActorId != v.BuyerId {
			v.UserCouponIds = nil
		}
		out.List = append(out.List, v)
	}
	return out, rows.Err()
}

func (s *Store) Notices(ctx context.Context, q *trade.Query) (*trade.NoticePage, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT n.id,o.id,o.title,n.status,n.reason,n.created_at,
 CASE WHEN o.buyer_id=$1 THEN 'buyer' ELSE 'seller' END
 FROM trade_notice n JOIN trade_order o ON o.id=n.order_id`+filter+
		" AND ($4::bigint=0 OR n.id<$4) ORDER BY n.id DESC LIMIT 30", q.ActorId, q.Role, q.Id, q.Before)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := new(trade.NoticePage)
	for rows.Next() {
		v := new(trade.Notice)
		if e = rows.Scan(&v.Id, &v.OrderId, &v.Title, &v.Status, &v.Reason, &v.CreatedAt, &v.Role); e != nil {
			return nil, e
		}
		out.List = append(out.List, v)
	}
	return out, rows.Err()
}
