package models

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	pb "baiyun/apps/promotion/rpc/promotion"
)

type Store struct{ DB *sql.DB }

var (
	ErrState   = errors.New("当前状态不允许该操作")
	ErrClosed  = errors.New("活动未开始、已暂停或已结束")
	ErrStock   = errors.New("优惠券已领完")
	ErrLimit   = errors.New("已达个人领取上限")
	ErrCode    = errors.New("兑换码无效或已使用")
	ErrChannel = errors.New("领取方式不符")
)

func (s *Store) Save(ctx context.Context, c *pb.Coupon, actor int64) (int64, error) {
	scopes, err := json.Marshal(append([]string{}, c.Scopes...))
	if err != nil {
		return 0, err
	}
	args := []any{c.Name, c.DiscountType, c.ThresholdAmount, c.DiscountValue, c.MaxDiscountAmount, c.TotalNum, c.UserLimit, c.ObtainWay, string(scopes)}
	query := `INSERT INTO promotion_coupon(name,discount_type,threshold_amount,discount_value,max_discount_amount,total_num,user_limit,obtain_way,scopes,creator_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`
	if c.Id != 0 {
		query = `UPDATE promotion_coupon SET name=$1,discount_type=$2,threshold_amount=$3,discount_value=$4,max_discount_amount=$5,
 total_num=$6,user_limit=$7,obtain_way=$8,scopes=$9 WHERE id=$10 AND issue_end=0 RETURNING id`
		args = append(args, c.Id)
	} else {
		args = append(args, actor)
	}
	var id int64
	err = s.DB.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrState
	}
	return id, err
}

func (s *Store) change(ctx context.Context, query string, args ...any) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrState
	}
	return id, err
}

func (s *Store) DeleteDraft(ctx context.Context, id int64) (int64, error) {
	return s.change(ctx, "DELETE FROM promotion_coupon WHERE id=$1 AND issue_end=0 RETURNING id", id)
}

func (s *Store) Pause(ctx context.Context, id int64) (int64, error) {
	return s.change(ctx, `UPDATE promotion_coupon SET paused=true WHERE id=$1 AND NOT paused
 AND issue_end>extract(epoch from clock_timestamp()) AND issue_num<total_num RETURNING id`, id)
}

// 恢复发放沿用原时间和库存，禁止已经发放的优惠券被改写。
func (s *Store) Issue(ctx context.Context, r *pb.IssueRequest) (int64, error) {
	if r.IssueEndTime == 0 {
		return s.change(ctx, `UPDATE promotion_coupon SET paused=false WHERE id=$1 AND paused
 AND issue_end>extract(epoch from clock_timestamp()) AND issue_num<total_num RETURNING id`, r.Id)
	}
	return s.change(ctx, `UPDATE promotion_coupon SET issue_begin=GREATEST($2::bigint,floor(extract(epoch from statement_timestamp()))::bigint),
 issue_end=$3,term_days=$4,term_begin=$5,term_end=$6
 WHERE id=$1 AND issue_end=0 AND $3>extract(epoch from statement_timestamp()) RETURNING id`,
		r.Id, r.IssueBeginTime, r.IssueEndTime, r.TermDays, r.TermBeginTime, r.TermEndTime)
}

// 每次只锁一张活动行。所有领取渠道共用事务，检查时间以取得锁后的数据库时钟为准。
func (s *Store) Claim(ctx context.Context, r *pb.ClaimRequest) (int64, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	var c pb.Coupon
	var paused bool
	e = tx.QueryRowContext(ctx, `SELECT obtain_way,issue_begin,issue_end,paused,issue_num,total_num,user_limit,term_days,term_begin,term_end
 FROM promotion_coupon WHERE id=$1 FOR UPDATE`, r.CouponId).Scan(&c.ObtainWay, &c.IssueBeginTime, &c.IssueEndTime, &paused, &c.IssueNum, &c.TotalNum, &c.UserLimit, &c.TermDays, &c.TermBeginTime, &c.TermEndTime)
	if e != nil {
		return 0, e
	}
	if (c.ObtainWay == 2) != (r.Serial > 0) {
		return 0, ErrChannel
	}
	var now int64
	var count int32
	var redeemed bool
	e = tx.QueryRowContext(ctx, `SELECT floor(extract(epoch from clock_timestamp()))::bigint,
 (SELECT count(*) FROM promotion_user_coupon WHERE coupon_id=$1 AND user_id=$2),
 EXISTS(SELECT 1 FROM promotion_user_coupon WHERE coupon_id=$1 AND code_serial=$3)`, r.CouponId, r.ActorId, r.Serial).Scan(&now, &count, &redeemed)
	if e != nil {
		return 0, e
	}
	if paused || now < c.IssueBeginTime || now >= c.IssueEndTime {
		return 0, ErrClosed
	}
	if redeemed || r.Serial > c.TotalNum {
		return 0, ErrCode
	}
	if c.IssueNum >= c.TotalNum {
		return 0, ErrStock
	}
	if count >= c.UserLimit {
		return 0, ErrLimit
	}
	if r.CheckOnly {
		return r.CouponId, nil
	}
	begin, end := c.TermBeginTime, c.TermEndTime
	if c.TermDays > 0 {
		begin = now
		end = now + int64(c.TermDays)*86400
	}
	var id int64
	e = tx.QueryRowContext(ctx, `INSERT INTO promotion_user_coupon(coupon_id,user_id,claimed_at,valid_from,valid_until,code_serial)
 VALUES($1,$2,$3,$4,$5,NULLIF($6::integer,0)) RETURNING id`, r.CouponId, r.ActorId, now, begin, end, r.Serial).Scan(&id)
	if e != nil {
		return 0, e
	}
	res, e := tx.ExecContext(ctx, "UPDATE promotion_coupon SET issue_num=issue_num+1 WHERE id=$1 AND issue_num<total_num", r.CouponId)
	if e != nil {
		return 0, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return 0, e
	}
	if n != 1 {
		return 0, ErrStock
	}
	return id, tx.Commit()
}
