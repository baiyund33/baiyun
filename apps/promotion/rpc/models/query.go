package models

import (
	"context"
	"database/sql"
	"encoding/json"

	pb "baiyun/apps/promotion/rpc/promotion"
)

// 在同一查询快照计算发放与使用状态，无需另外部署定时任务。
const nowSQL = "floor(extract(epoch from transaction_timestamp()))::bigint"
const fields = `c.id,c.name,c.discount_type,c.threshold_amount,c.discount_value,c.max_discount_amount,
 c.total_num,c.user_limit,c.obtain_way,c.scopes,c.issue_begin,c.issue_end,c.term_days,c.term_begin,c.term_end,c.issue_num,
 CASE WHEN c.issue_end=0 THEN 1 WHEN c.issue_end<=` + nowSQL + ` OR c.issue_num>=c.total_num THEN 4
 WHEN c.paused THEN 5 WHEN c.issue_begin>` + nowSQL + ` THEN 2 ELSE 3 END`
const walletFields = `u.id,u.valid_from,u.valid_until,
 CASE WHEN u.used_at IS NOT NULL THEN 2 WHEN u.locked_order_id IS NOT NULL THEN 4 WHEN u.valid_until<=` + nowSQL + ` THEN 3
 WHEN u.valid_from>` + nowSQL + ` THEN 0 ELSE 1 END`

func readCoupon(row *sql.Rows) (*pb.Coupon, error) {
	c := new(pb.Coupon)
	var scopes []byte
	err := row.Scan(&c.Id, &c.Name, &c.DiscountType, &c.ThresholdAmount, &c.DiscountValue, &c.MaxDiscountAmount,
		&c.TotalNum, &c.UserLimit, &c.ObtainWay, &scopes, &c.IssueBeginTime, &c.IssueEndTime, &c.TermDays, &c.TermBeginTime,
		&c.TermEndTime, &c.IssueNum, &c.Status, &c.Claimed, &c.UserCouponId, &c.ValidFrom, &c.ValidUntil, &c.UseStatus)
	if err != nil {
		return nil, err
	}
	return c, json.Unmarshal(scopes, &c.Scopes)
}
func list(rows *sql.Rows) ([]*pb.Coupon, error) {
	defer rows.Close()
	var result []*pb.Coupon
	for rows.Next() {
		c, e := readCoupon(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (s *Store) Page(ctx context.Context, q *pb.PageRequest) (*pb.CouponPage, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	from := " FROM promotion_coupon c WHERE ($1::bigint=0 OR c.id=$1)"
	args := []any{q.CouponId}
	order := " ORDER BY c.id DESC"
	extra := "0,0,0,0,0"
	switch q.View {
	case "wallet":
		from = " FROM promotion_coupon c JOIN promotion_user_coupon u ON u.coupon_id=c.id WHERE u.user_id=$1"
		args[0] = q.ActorId
		order = " ORDER BY u.id DESC"
		extra = "0," + walletFields
	case "center":
		from = ` FROM promotion_coupon c WHERE c.obtain_way=1 AND NOT c.paused AND c.issue_begin<=` + nowSQL + ` AND c.issue_end>` + nowSQL + ` AND c.issue_num<c.total_num AND $1::bigint>0`
		args[0] = q.ActorId
		extra = "(SELECT count(*) FROM promotion_user_coupon u WHERE u.coupon_id=c.id AND u.user_id=$1),0,0,0,0"
	case "admin":
	default:
		return nil, ErrState
	}
	out := new(pb.CouponPage)
	if e = tx.QueryRowContext(ctx, "SELECT count(*)"+from, args...).Scan(&out.Total); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT "+fields+","+extra+from+order+" LIMIT $2 OFFSET $3", args[0], q.PageSize, int64(q.PageNo-1)*int64(q.PageSize))
	if e != nil {
		return nil, e
	}
	out.List, e = list(rows)
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}

// 自动试算同一活动选择最早过期的一张。手选时同时约束持有人与券实例 ID。
func (s *Store) Eligible(ctx context.Context, r *pb.QuoteRequest, category string) ([]*pb.Coupon, error) {
	query := "SELECT DISTINCT ON(c.id) " + fields + ",0," + walletFields + `
 FROM promotion_coupon c JOIN promotion_user_coupon u ON u.coupon_id=c.id
 WHERE u.user_id=$1 AND u.used_at IS NULL AND u.locked_order_id IS NULL AND u.valid_from<=` + nowSQL + " AND u.valid_until>" + nowSQL + `
 AND (c.scopes='[]'::jsonb OR c.scopes ? $2::text)
 AND (coalesce(cardinality($3::bigint[]),0)=0 OR u.id=ANY($3))
 ORDER BY c.id,u.valid_until,u.id`
	rows, e := s.DB.QueryContext(ctx, query, r.ActorId, category, r.UserCouponIds)
	if e != nil {
		return nil, e
	}
	return list(rows)
}

// 整批序号由库存确定，按页读取核销情况，无需批量保存明文兑换码。
func (s *Store) Codes(ctx context.Context, r *pb.PageRequest) (*pb.CodePage, error) {
	out := new(pb.CodePage)
	e := s.DB.QueryRowContext(ctx, "SELECT total_num FROM promotion_coupon WHERE id=$1 AND obtain_way=2 AND issue_end>0", r.CouponId).Scan(&out.Total)
	if e != nil {
		return nil, e
	}
	offset := int64(r.PageNo-1) * int64(r.PageSize)
	end := min(out.Total, offset+int64(r.PageSize))
	if offset >= end {
		return out, nil
	}
	rows, e := s.DB.QueryContext(ctx, `SELECT n,u.id IS NOT NULL FROM generate_series($2::int,$3::int) AS n
 LEFT JOIN promotion_user_coupon u ON u.coupon_id=$1 AND u.code_serial=n ORDER BY n`, r.CouponId, offset+1, end)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		v := new(pb.Code)
		if e = rows.Scan(&v.Serial, &v.Redeemed); e != nil {
			return nil, e
		}
		out.List = append(out.List, v)
	}
	return out, rows.Err()
}
