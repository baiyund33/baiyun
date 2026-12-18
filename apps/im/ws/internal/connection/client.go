package connection

import (
	"context"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// SendContext让群广播连同“等待写锁”的时间一起受截止时间限制。
func (c *Client) SendContext(ctx context.Context, messageType int, data []byte) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for !c.writeMu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-ticker.C:
		}
	}
	defer c.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if err := c.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	return c.conn.WriteMessage(messageType, data)
}

// Client 为一条 WebSocket 连接提供安全的消息写入。
// 包装一条 WebSocket 连接，让多个任务给这条连接发送消息时，能够排队写入。
type Client struct {
	// 保存已经建立好的 WebSocket 连接
	conn *websocket.Conn
	// 互斥锁，保证普通消息写入时一次只有一个任务操作
	writeMu sync.Mutex // 互斥锁  不区分读写

	// 为什么需要锁？
	//假设用户18打开一个聊天窗口，用户16和用户20同时给他发消息：
	//16的处理任务 ─┐
	//             ├→ 18的同一条连接
	//20的处理任务 ─┘
	//这两个任务可能同时执行。Gorilla WebSocket 不允许多个任务同时调用普通消息写入方法，所以需要排队。
	// 16 → 连接A → 服务器读取 → 连接C → 18
	// 20 → 连接B → 服务器读取 → 连接C → 18
}

func NewClient(conn *websocket.Conn) *Client {
	return &Client{
		conn: conn,
	}
}

// Send 串行发送消息，避免多个 goroutine 同时写入连接。
// Client.Send 是服务器通过某一条 WebSocket 连接，把数据发送到连接另一端的浏览器。
// 服务器 → 该用户的WebSocket连接 → 该用户的浏览器
func (c *Client) Send(messageType int, data []byte) error {
	// 发送前先取得锁
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	// 限制本次写入最多等待10秒。
	if err := c.conn.SetWriteDeadline(
		time.Now().Add(10 * time.Second),
	); err != nil {
		return err
	}
	// 这一行才把消息写入 WebSocket。
	// 它返回 error，所以可以直接把结果返回给调用方：
	//- nil：本次写入没有报告错误。
	//- 非 nil：调用方需要处理发送失败。
	return c.conn.WriteMessage(messageType, data)
}

// 这里只关闭底层连接。handler 的读取通常会因此返回错误，随后 handler 退出，执行之前登记的：
// defer svcCtx.Connections.Remove(userID, client)
// 所以：Close 负责关闭连接，Remove 负责移除登记。
func (c *Client) Close() error {
	return c.conn.Close()
}
