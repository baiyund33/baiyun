实现**在线消息转发**：找到接收人的连接，把标准聊天消息发过去。

本步调用流程：

```
解析JSON → 校验参数 → 检查好友权限
    → 查询接收人连接 → 发送消息 → 向发送方返回同一消息
```

**1. Client 增加关闭方法**

在 [client.go](E:/code/baiyun/apps/im/ws/internal/connection/client.go) 末尾添加：

```go
// Close 关闭连接，使对应handler退出并清理登记。
func (c *Client) Close() error {
	return c.conn.Close()
}
```

发送失败时关闭失效连接，原 handler 的 `defer Remove(...)` 会清理登记。`Close` 可以与其他连接操作并发调用。

**2. 实现转发业务**

创建 [sendmessage.go](E:/code/baiyun/apps/im/ws/internal/logic/sendmessage.go)：

```go
package logic

import (
	"encoding/json"
	"errors"
	"time"

	"baiyun/apps/im/ws/internal/types"

	"github.com/gorilla/websocket"
)

// SendChatMessage 转发消息，返回用于发送方展示的JSON。
func (l *WsConnectLogic) SendChatMessage(
	fromID int64,
	req *types.SendMessageRequest,
) ([]byte, error) {
	if err := ValidateSendMessage(fromID, req); err != nil {
		return nil, err
	}
	if err := l.CheckChatPermission(fromID, req.ToUserID); err != nil {
		return nil, err
	}

	targets := l.svcCtx.Connections.Get(req.ToUserID)
	if len(targets) == 0 {
		return nil, errors.New("对方当前不在线")
	}

	// 发送人和时间由服务器提供，不能由客户端冒充。
	message := types.ChatMessage{
		Type:       "chat",
		FromUserID: fromID,
		ToUserID:   req.ToUserID,
		Content:    req.Content,
		SentAt:     time.Now().Unix(),
	}

	data, err := json.Marshal(message)
	if err != nil {
		return nil, errors.New("消息编码失败")
	}

	successCount := 0
	for _, target := range targets {
		if err := target.Send(websocket.TextMessage, data); err != nil {
			// 关闭失效连接，但继续尝试对方的其他连接。
			_ = target.Close()
			continue
		}
		successCount++
	}

	if successCount == 0 {
		return nil, errors.New("发送失败，对方连接已不可用")
	}

	return data, nil
}
```

**3. handler 改为统一调用**

在 [wsconnecthandler.go](E:/code/baiyun/apps/im/ws/internal/handler/wsconnecthandler.go) 中，保留消息类型检查和 `json.Unmarshal`。

将它们后面的**参数校验、权限检查和原回显三段**整体替换为：

```go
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
```

旧校验不要重复保留，因为新业务方法已统一执行，避免每条消息重复调用权限 RPC。

**详细学习要点**

|代码|含义|
|---|---|
|`Connections.Get(req.ToUserID)`|获取接收人当前登记的连接快照|
|`len(targets) == 0`|没有登记连接，当前不支持离线发送|
|`time.Now().Unix()`|服务器时间，单位为秒|
|`json.Marshal(message)`|将结构体转换为 JSON 字节|
|`target.Send(...)`|使用目标连接自己的写锁发送|
|`successCount++`|成功写入的连接数量增加一|

为什么遍历所有连接？对方可能同时打开两个页面，每个页面都应该收到消息。某条连接失败，不应阻止其他正常连接接收。

为什么至少一个成功就返回成功？本阶段定义为：**至少向对方一条连接写入成功**。不保证所有页面都收到，也不代表对方已阅读；部分成功后无法撤回已发送的消息。

为什么返回 `[]byte`？这就是已经生成的标准 JSON，handler 可以直接返回给发送方，无需再次编码。
