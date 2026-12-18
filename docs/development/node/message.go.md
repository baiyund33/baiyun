**1. 创建文件**

创建 [message.go](E:/code/baiyun/apps/im/ws/internal/types/message.go)，内容如下：

```
package types

// SendMessageRequest 是客户端发送给服务器的消息。
type SendMessageRequest struct {
	ToUserID int64  `json:"toUserId"`
	Content  string `json:"content"`
}

// ChatMessage 是服务器发送给接收方的消息。
type ChatMessage struct {
	Type       string `json:"type"`
	FromUserID int64  `json:"fromUserId"`
	ToUserID   int64  `json:"toUserId"`
	Content    string `json:"content"`
	SentAt     int64  `json:"sentAt"`
}
```

**2. 理解两种结构体的区别**

客户端发送：

```
{
  "toUserId": 17,
  "content": "你好"
}
```

服务器以后组装并转发：

```
{
  "type": "chat",
  "fromUserId": 16,
  "toUserId": 17,
  "content": "你好",
  "sentAt": 1791800000
}
```

以上是格式示例，转发功能尚未实现。

**详细学习要点**

| 字段           | 作用                   | 谁提供                |
| ------------ | -------------------- | ------------------ |
| `ToUserID`   | 接收人的用户 ID            | 客户端                |
| `Content`    | 聊天正文                 | 客户端                |
| `Type`       | 消息类别，聊天消息使用 `"chat"` | 服务器                |
| `FromUserID` | 发送人的用户 ID            | 服务器从握手验证的 JWT 身份取得 |
| `SentAt`     | 服务器生成消息的时间，Unix 秒数   | 服务器                |

**为什么客户端不传 `FromUserID`？**

因为客户端参数可以伪造。发送人必须使用握手时验证得到的 `userID`，不能允许客户端冒充别人。

**`json:"toUserId"` 是什么？**

它是结构体标签，指定 Go 字段对应的 JSON 名称：

```
Go字段 ToUserID ↔ JSON字段 toUserId
```

字段首字母大写，`encoding/json` 才能正常读取、写入这些字段。

**为什么这里不用 proto？**

当前是浏览器与 WebSocket 服务之间的 JSON 消息协议，用 Go 结构体描述。服务之间的 RPC 调用仍由 `.proto` 定义，两者用途不同。

**定义结构体会自动转发吗？**

不会。这一步只确定数据格式。接下来才实现：

```
解析JSON → 校验参数 → 校验好友关系 → 查询接收方连接 → Send发送
```
