// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"baiyun/apps/im/ws/internal/connection"
	"baiyun/apps/im/ws/internal/types"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"baiyun/apps/im/ws/internal/logic"
	"baiyun/apps/im/ws/internal/svc"

	"github.com/gorilla/websocket"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// ① 接收服务依赖，返回请求处理函数
func wsConnectHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	// ② 准备连接升级器
	upgrader := websocket.Upgrader{
		// HandshakeTimeout	限制升级握手的等待时间
		HandshakeTimeout: 5 * time.Second,

		// 只协商应用协议，不把登录令牌返回给浏览器。
		// Subprotocols	服务端允许协商的应用子协议
		Subprotocols: []string{"baiyun"},

		// 只允许配置中的浏览器来源建立连接。
		// CheckOrigin	检查发起连接的网页来源是否在白名单中
		CheckOrigin: func(r *http.Request) bool {
			// 从客户端的 HTTP 请求头中获取 Origin 字段的值。
			origin := r.Header.Get("Origin")
			for _, allowed := range svcCtx.Config.AllowedOrigins {
				if origin == allowed {
					return true
				}
			}
			return false
		},
	}

	// w用于HTTP响应和升级握手；升级后的WebSocket消息通过conn或Client发送。
	// r *http.Request（读输入）：代表客户端发来的请求。用于获取请求路径、Method、URL 参数、Header、请求体 Body 等。
	return func(w http.ResponseWriter, r *http.Request) {
		// ③建立连接前验证登录身份。 调用身份验证
		userID, expires, err := authenticateWS(
			r,
			svcCtx.Config.Auth.AccessSecret,
		)
		// 验证成功，得到用户ID；失败则返回 HTTP 401，并结束本次请求：
		if err != nil {
			// { ... }：**复合字面量（Composite Literal）**语法，表示在声明的同时直接对其赋初值。
			httpx.WriteJson(w, http.StatusUnauthorized, map[string]string{
				"message": err.Error(),
			})
			return
		}

		// 将已验证的身份交给后续业务逻辑。
		// 把已验证的用户 ID 放入上下文，让后面的业务逻辑知道当前是谁在连接。
		// ④ 把身份和服务依赖交给logic
		ctx := context.WithValue(
			r.Context(),
			"userId",
			strconv.FormatInt(userID, 10),
		)
		// ctx    → 当前请求的上下文，携带用户身份
		// svcCtx → 共享工具箱，提供RPC、Model、连接管理器
		// 构造函数把它们分别保存到 l.ctx、l.svcCtx。
		l := logic.NewWsConnectLogic(ctx, svcCtx)
		// 业务调用
		if err := l.WsConnect(); err != nil {
			httpx.ErrorCtx(ctx, w, err)
			return
		}

		// 写出握手响应 当前握手请求 不额外添加自定义握手响应头
		// ⑤ 将HTTP连接升级为WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			// Upgrade 已处理握手失败响应，不再写 HTTP 响应。
			return
		}
		// 内层处理函数退出时关闭连接，不是执行到这里立即关闭。
		defer conn.Close()
		// 长连接也必须在签名令牌到期时停止接收和发送。
		expiry := time.AfterFunc(time.Until(expires), func() { _ = conn.Close() })
		defer expiry.Stop()

		// ⑥ 包装并登记连接
		// 只有请求匹配 GET /ws，并通过鉴权和 WebSocket 握手检查，才会升级并登记。
		// 一条 WebSocket 连接建立成功后只登记一次，后续消息复用它；连接处理结束时通过 defer Remove 移除登记。
		client := connection.NewClient(conn)

		// 握手成功后，将连接登记到当前用户的连接集合。
		registry := svcCtx.Connections
		inquiryScope := r.URL.Query().Get("scope") == "inquiry"
		if inquiryScope {
			registry = svcCtx.InquiryConnections
		}
		registry.Add(userID, client)

		// 当前请求处理结束时，移除这条连接的登记。
		defer registry.Remove(userID, client)

		// 限制单条消息大小，最多64 KiB。
		conn.SetReadLimit(64 * 1024)

		// 收到心跳回应，延长连接的等待时间。
		// SetPongHandler是登记一个处理函数，此处不会立即执行函数内部代码。
		conn.SetPongHandler(func(string) error {
			return conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		})

		// 通知后台心跳任务：连接已经结束。
		// done 是一个channel，可以先理解为任务之间传递通知的通道。
		done := make(chan struct{})
		defer close(done) // handler退出时，发出结束通知。

		// 后台定期发送心跳，不阻塞下面的消息读取。
		go func() {
			ticker := time.NewTicker(20 * time.Second)
			defer ticker.Stop() // 心跳 goroutine 退出时，`ticker.Stop()` 停止定时器，释放相关资源。

			for {
				select {
				// 等到定时事件，执行发送。
				case <-ticker.C:
					err := conn.WriteControl(
						// websocket.PingMessage	发送Ping控制帧
						// nil	不附带额外内容
						// 当前时间＋10秒	本次控制帧写入的截止时间
						websocket.PingMessage,
						nil,
						time.Now().Add(10*time.Second),
					)
					// 关闭连接并退出心跳任务
					if err != nil {
						conn.Close()
						return
					}
				// chan struct{}`不传业务数据，只用来通知：“这个连接已经结束”。
				// done关闭后，这个分支就可以执行。
				case <-done:
					return // 退出心跳任务
				}
			}
		}()

		// 消息读取循环
		for {
			// 60秒未收到消息或心跳回应，则释放连接。
			// SetReadDeadline给这条当前浏览器与服务器之间的 WebSocket连接的读取操作设置截止时间，避免无限等待。
			if err := conn.SetReadDeadline(time.Now().Add(60 * time.Second)); err != nil {
				return
			}

			// 等待并读取当前 WebSocket 连接上，对方发来的一条完整消息
			// 例如连接属于16，16发送：  {"toUserId":18,"content":"你好"}
			messageType, message, err := conn.ReadMessage()
			// 读取失败，就结束当前连接处理
			if err != nil {
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					// 当前连接读取超时，尽力通知连接所属用户（本例为16），随后退出并清理。
					// 向当前WebSocket连接发送控制帧。
					// _表示忽略发送结果：连接可能已经失效，所以这里只尽力通知。
					_ = conn.WriteControl(
						// 控制帧类型：关闭通知。
						websocket.CloseMessage,
						// 将“关闭状态码＋关闭原因”编码为WebSocket关闭消息内容。
						websocket.FormatCloseMessage(
							websocket.CloseGoingAway,
							"连接超时",
						),
						// 本次关闭通知的写入截止时间：当前时间之后3秒。
						time.Now().Add(3*time.Second),
					)
				}
				// WriteControl：发送关闭通知；真正释放连接由后面的 return 触发 defer conn.Close()
				return
			}

			// 当前聊天协议只接受文本消息。
			if messageType != websocket.TextMessage {
				// 把错误信息包装成约定的 JSON 格式，通过当前长连接发送给前端，并且不中断 WebSocket 连接。
				// 向当前发送人（本例为16）回复错误；回复成功则继续读取，失败则退出。
				if err := sendWSError(client, "只支持文本JSON消息"); err != nil {
					return
				}
				continue
			}

			// 将JSON转换成Go请求结构体。
			var req types.SendMessageRequest
			if err := json.Unmarshal(message, &req); err != nil {
				// 把错误信息包装成约定的 JSON 格式，通过当前长连接发送给前端，并且不中断 WebSocket 连接。
				if err := sendWSError(client, "消息JSON格式错误"); err != nil {
					return
				}
				continue
			}
			// 咨询专用连接只能向商品或咨询会话发送。
			if inquiryScope && req.InquiryAccountID == 0 && req.InquiryID == 0 {
				if err := sendWSError(client, "咨询窗口不能发送普通消息"); err != nil {
					return
				}
				continue
			}
			if !time.Now().Before(expires) {
				return
			}
			data, err := l.SendChatMessage(userID, &req)
			if err != nil {
				if err := sendWSError(client, err.Error()); err != nil {
					return
				}
				continue
			}

			// 将服务器生成的消息返回当前发送连接，供前端展示。
			if err := client.Send(websocket.TextMessage, data); err != nil {
				return
			}
		}
	}
}

// sendWSError 向当前连接返回业务错误。
func sendWSError(client *connection.Client, message string) error {
	data, err := json.Marshal(map[string]string{
		"type":    "error",
		"message": message,
	})
	if err != nil {
		return err
	}

	return client.Send(websocket.TextMessage, data)
}
