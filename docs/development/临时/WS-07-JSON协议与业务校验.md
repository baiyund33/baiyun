# WS阶段07：JSON协议与业务校验

上一阶段：[Client与安全发送](WS-06-Client与安全发送.md)。现在解决“发给谁、发送什么、发生错误怎么办”。

## 1. 只发送你好，服务器不知道接收人

WebSocket提供数据通道，但不会自动理解业务。我们自己约定发送格式：

```json
{"toUserId":18,"content":"你好"}
```

发送人不能由浏览器自行声称。当前handler使用握手时验证得到的userID作为发送人。

因此用户16不能通过加一个`fromUserId:20`就变成20。实际业务读取的是验证后的身份。

## 2. 结构体是JSON与Go之间的对应表

文件：[types/message.go](../../../apps/im/ws/internal/types/message.go)。

```go
type SendMessageRequest struct {
    ToUserID int64  `json:"toUserId"`
    Content  string `json:"content"`
}
```

ToUserID是Go字段名；toUserId是网络JSON字段名。标签负责映射，两者不需要拼写完全相同。

这是WebSocket消息体的结构体，不是`.api`里普通HTTP请求的结构体。`im.api`只声明建立连接的GET路由，没有定义之后每条帧的业务格式。

## 3. handler负责把字节变成请求

当前[wsconnecthandler.go](../../../apps/im/ws/internal/handler/wsconnecthandler.go)的处理顺序：

```text
ReadMessage
  → 检查文本帧
  → json.Unmarshal
  → SendChatMessage
  → Client.Send返回结果
```

局部片段，省略了错误回复分支：

```go
var req types.SendMessageRequest
err := json.Unmarshal(data, &req)
```

data是ReadMessage收到的`[]byte`。`&req`让解码器可以把字段写进req。

Unmarshal返回的是解码错误，不是业务校验结果。合法JSON也可能含空正文或负数ID，仍须下一步检查。

当前没有启用拒绝未知字段的严格解码；额外字段通常被忽略。缺少字段则保留Go零值，例如缺少接收人得到0，再由校验拒绝。

## 4. 业务校验为什么单独放一个文件

文件：[logic/message.go](../../../apps/im/ws/internal/logic/message.go)，函数`ValidateSendMessage`。

它只依赖输入，不需要连接、数据库或ServiceContext，因此是普通包函数，不用`l.`调用。

检查顺序如下：

| 输入 | 拒绝原因 |
| --- | --- |
| req为nil | 没有可读取的请求 |
| ToUserID小于等于0 | 用户ID无效 |
| ToUserID等于fromID | 当前不支持给自己发送 |
| TrimSpace(Content)为空 | 空消息或全空白消息 |
| RuneCountInString(Content)大于1000 | 超过正文字符上限 |

TrimSpace这里只用于判断是否为空，当前保存和推送仍使用原Content，没有自动去除用户正文两侧空白。

字符数量和字节数量不同。中文通常占多个UTF-8字节，不能用len直接表达“最多1000个字符”。ReadLimit的64KiB是帧读取层限制，两种限制负责不同问题。

## 5. 教学阶段：先回复规范化消息

为了理解协议，可以先想象完成校验后组装：

```go
// 阶段教学局部片段；当前实现还包含权限、保存和转发。
message := types.ChatMessage{
    Type:       "chat",
    FromUserID: fromID,
    ToUserID:   req.ToUserID,
    Content:    req.Content,
    SentAt:     time.Now().Unix(),
}
return json.Marshal(message)
```

这里返回`[]byte,error`，只是把消息编码交给handler。**return本身不会发送网络数据**；handler后续的client.Send才发送给浏览器。

这个早期演示只回复当前连接；真正转发是下一阶段。

现在实际ChatMessage还包含ID、Delivery，它们来自第9阶段，不能在早期无数据库教学中假装有可靠保存结果。

## 6. 错误也要有约定

当前handler的sendWSError返回类似：

```json
{"type":"error","message":"消息格式异常"}
```

Type区分聊天与错误。普通业务错误发送一次错误帧后continue，继续等待下一条消息；网络读写失败则退出并清理连接。

为什么不用return结束所有错误？用户少写一个JSON逗号不意味着整条连接必须销毁；失效的网络连接则无法继续工作。

这些错误是已升级连接上的消息。握手前JWT失败仍是HTTP401，不能混为同一种响应。

## 7. 调用关系再看一遍

```text
浏览器JSON文本
 → handler读取/解码
 → logic校验和处理
 → logic返回JSON字节
 → handler用Client.Send回复
```

handler理解WebSocket和JSON；logic理解用户ID、正文和后续好友业务；Client只负责安全写入字节。

## 8. 自查与当前限制

能说明为什么发送人不出现在请求中、为什么需要&req、为什么校验通过还不代表能聊天，就可进入下一阶段。

当前协议没有客户端请求ID，同一正文的多次发送无法仅凭正文建立可靠重试去重。前端限制单条等待回执，这是现有方案的边界。

参考`apps/im/ws/websocket/message.go`的业务消息结构；本项目采用简单文本单聊协议，暂不引入群聊或复杂路由枚举。

下一阶段：[好友权限与在线转发](WS-08-好友权限与在线转发.md)。
