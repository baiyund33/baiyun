package svc

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/zeromicro/go-zero/core/logx"
)

// 只把数据库中已提交的事件发给买卖双方。断线期间的事件由通知列表补查。
func (s *ServiceContext) StartOrders(dsn string) func() {
	if dsn == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			s.listenOrders(ctx, dsn)
			if ctx.Err() != nil {
				return
			}
			logx.Error("订单通知监听断开，稍后重连")
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (s *ServiceContext) listenOrders(ctx context.Context, dsn string) {
	c, e := pgx.Connect(ctx, dsn)
	if e != nil {
		return
	}
	defer c.Close(context.Background())
	if _, e = c.Exec(ctx, "LISTEN baiyun_trade"); e != nil {
		return
	}
	var last int64
	for {
		n, e := c.WaitForNotification(ctx)
		if e != nil {
			return
		}
		id, e := strconv.ParseInt(n.Payload, 10, 64)
		if e != nil || id <= 0 || id == last {
			continue
		}
		var buyer, seller, orderID, state int64
		e = c.QueryRow(ctx, `SELECT o.buyer_id,o.seller_id,o.id,n.status FROM trade_notice n JOIN trade_order o ON o.id=n.order_id WHERE n.id=$1`, id).Scan(&buyer, &seller, &orderID, &state)
		if e == pgx.ErrNoRows {
			continue
		}
		if e != nil {
			return
		}
		last = id
		data, _ := json.Marshal(struct {
			Type    string `json:"type"`
			ID      int64  `json:"id"`
			OrderID int64  `json:"orderId"`
			Status  int64  `json:"status"`
		}{"order", id, orderID, state})
		for _, uid := range []int64{buyer, seller} {
			clients := append(s.Connections.Get(uid), s.InquiryConnections.Get(uid)...)
			send, stop := context.WithTimeout(ctx, time.Second)
			for _, client := range clients {
				if err := client.SendContext(send, websocket.TextMessage, data); err != nil && ctx.Err() == nil {
					_ = client.Close()
				}
			}
			stop()
		}
	}
}
