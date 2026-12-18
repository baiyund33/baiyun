package models

import (
	"context"
	"errors"

	pb "baiyun/apps/account/rpc/account"
)

var ErrInquiryRate = errors.New("inquiry rate exceeded")

// 首条消息只传商品，买家取自登录身份。后续回复只能指向已有会话。
// 商品共享锁与卖家下架、删除互斥，会话行锁串行化回复与屏蔽。
func (s *Store) SendInquiry(ctx context.Context, in *pb.InquirySend) (*pb.InquiryMessage, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	actor := in.ActorId
	// 跨连接对同一发送者限速，避免并发请求同时通过计数检查。
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('inquiry:' || $1::bigint::text,0))", actor); e != nil {
		return nil, e
	}
	var limited bool
	if e = tx.QueryRowContext(ctx, `SELECT count(*)>=20 FROM market_inquiry_message
 WHERE sender_id=$1 AND sent_at>clock_timestamp()-interval '10 seconds'`, actor).Scan(&limited); e != nil {
		return nil, e
	}
	if limited {
		return nil, ErrInquiryRate
	}
	thread := in.ThreadId
	if thread == 0 {
		e = tx.QueryRowContext(ctx, `INSERT INTO market_inquiry(account_id,buyer_id,seller_id)
 SELECT id,$1,seller_id FROM market_account WHERE id=$2 AND seller_id<>$1 AND status=1 AND deleted_at IS NULL
 ON CONFLICT(account_id,buyer_id) DO UPDATE SET buyer_id=EXCLUDED.buyer_id
 RETURNING id`, actor, in.AccountId).Scan(&thread)
		if e != nil {
			return nil, e
		}
	}
	m := &pb.InquiryMessage{ThreadId: thread, FromUserId: actor, Content: in.Content}
	e = tx.QueryRowContext(ctx, `SELECT t.account_id,CASE WHEN t.buyer_id=$1 THEN t.seller_id ELSE t.buyer_id END
 FROM market_inquiry t JOIN market_account a ON a.id=t.account_id AND a.seller_id=t.seller_id
 WHERE t.id=$2 AND $1 IN(t.buyer_id,t.seller_id) AND NOT t.buyer_blocked AND NOT t.seller_blocked
 AND a.status=1 AND a.deleted_at IS NULL FOR SHARE OF a FOR UPDATE OF t`, actor, thread).Scan(&m.AccountId, &m.ToUserId)
	if e != nil {
		return nil, e
	}
	e = tx.QueryRowContext(ctx, `INSERT INTO market_inquiry_message(thread_id,sender_id,content)
 VALUES($1,$2,$3) RETURNING id,floor(extract(epoch from sent_at))::bigint`, thread, actor, in.Content).Scan(&m.Id, &m.SentAt)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE market_inquiry SET latest_id=$1 WHERE id=$2", m.Id, thread); e != nil {
		return nil, e
	}
	return m, tx.Commit()
}

const threadSelect = `SELECT t.id,t.account_id,t.buyer_id,t.seller_id,left(a.account_desc,80),left(m.content,80),t.latest_id,
 (a.status=1 AND a.deleted_at IS NULL AND a.seller_id=t.seller_id AND NOT t.buyer_blocked AND NOT t.seller_blocked),
 CASE WHEN t.buyer_id=$1 THEN t.buyer_blocked ELSE t.seller_blocked END
 FROM market_inquiry t JOIN market_account a ON a.id=t.account_id
 JOIN market_inquiry_message m ON m.id=t.latest_id AND m.thread_id=t.id
 WHERE $1 IN(t.buyer_id,t.seller_id) `

func readThread(r interface{ Scan(...any) error }) (*pb.InquiryThread, error) {
	t := new(pb.InquiryThread)
	err := r.Scan(&t.Id, &t.AccountId, &t.BuyerId, &t.SellerId, &t.Title, &t.Preview, &t.LatestId, &t.Active, &t.Blocked)
	return t, err
}

func (s *Store) Inbox(ctx context.Context, q *pb.InquiryQuery) (*pb.InquiryList, error) {
	rows, e := s.DB.QueryContext(ctx, threadSelect+" AND ($2::bigint=0 OR t.latest_id<$2) ORDER BY t.latest_id DESC LIMIT 30", q.ActorId, q.Before)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := new(pb.InquiryList)
	for rows.Next() {
		t, e := readThread(rows)
		if e != nil {
			return nil, e
		}
		out.Threads = append(out.Threads, t)
	}
	return out, rows.Err()
}

func (s *Store) History(ctx context.Context, q *pb.InquiryQuery) (*pb.InquiryLog, error) {
	// 按商品查找只返回当前买家自己的会话。卖家必须通过收件箱的会话 ID 打开。
	t, e := readThread(s.DB.QueryRowContext(ctx, threadSelect+` AND (t.id=$2 OR (t.account_id=$3 AND t.buyer_id=$1))`, q.ActorId, q.ThreadId, q.AccountId))
	if e != nil {
		return nil, e
	}
	rows, e := s.DB.QueryContext(ctx, `SELECT id,sender_id,content,floor(extract(epoch from sent_at))::bigint
 FROM market_inquiry_message WHERE thread_id=$1 AND ($2::bigint=0 OR id<$2) AND id<=$3 ORDER BY id DESC LIMIT 50`, t.Id, q.Before, t.LatestId)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := &pb.InquiryLog{Thread: t}
	for rows.Next() {
		m := &pb.InquiryMessage{ThreadId: t.Id, AccountId: t.AccountId}
		if e = rows.Scan(&m.Id, &m.FromUserId, &m.Content, &m.SentAt); e != nil {
			return nil, e
		}
		m.ToUserId = t.BuyerId
		if m.FromUserId == t.BuyerId {
			m.ToUserId = t.SellerId
		}
		out.Messages = append(out.Messages, m)
	}
	return out, rows.Err()
}

func (s *Store) Block(ctx context.Context, q *pb.InquiryBlock) (*pb.InquiryThread, error) {
	var id int64
	e := s.DB.QueryRowContext(ctx, `UPDATE market_inquiry SET
 buyer_blocked=CASE WHEN buyer_id=$1 THEN $3 ELSE buyer_blocked END,
 seller_blocked=CASE WHEN seller_id=$1 THEN $3 ELSE seller_blocked END
 WHERE id=$2 AND $1 IN(buyer_id,seller_id) RETURNING id`, q.ActorId, q.ThreadId, q.Blocked).Scan(&id)
	if e != nil {
		return nil, e
	}
	return readThread(s.DB.QueryRowContext(ctx, threadSelect+" AND t.id=$2", q.ActorId, id))
}
