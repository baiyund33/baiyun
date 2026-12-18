# WS阶段06：Client与安全发送

上一阶段：[在线连接管理](WS-05-在线连接管理.md)。本阶段对照当前代码，理解为什么Manager保存的最终是`*Client`。

## 1. 找到连接以后，还有什么问题

假设用户18打开一个聊天窗口。用户16和用户20同时给18发消息，它们各自的handler都想写入18的同一条连接。

Manager的锁只保护登记表。Get返回连接以后已经释放锁，不能保证两次网络写入互不重叠。

因此我们需要第二种保护：**针对每条连接，让普通消息写入排队。**

## 2. Client不是另一个用户

文件：[client.go](../../../apps/im/ws/internal/connection/client.go)。

这里的Client是我们给一条WebSocket连接加的包装。它与RPC客户端不是同一个概念。

```go
type Client struct {
    conn    *websocket.Conn
    writeMu sync.Mutex
}
```

请把它理解为“通道+通道的写入钥匙”：conn负责传输，writeMu决定现在谁能写。

`*Client`表示这个包装对象的指针。多处代码拿到同一指针，才会共用同一把锁。

```go
func NewClient(conn *websocket.Conn) *Client {
    return &Client{conn: conn}
}
```

构造函数没有新建网络连接，它只是包装Upgrade已经建立的conn。

**同一条conn只能创建一次Client，并让各处复用。** 如果重复包装，每个包装都有自己的锁，它们依然可以同时写同一连接。

## 3. Send为什么这样写

当前方法的核心代码：

```go
func (c *Client) Send(messageType int, data []byte) error {
    c.writeMu.Lock()
    defer c.writeMu.Unlock()

    if err := c.conn.SetWriteDeadline(
        time.Now().Add(10 * time.Second),
    ); err != nil {
        return err
    }
    return c.conn.WriteMessage(messageType, data)
}
```

我们从一次实际调用来读：

```go
target.Send(websocket.TextMessage, data)
```

target成为方法里的c；TextMessage表示文本帧；data是待发送的字节。

1. Lock：取得当前连接的写锁。别人正在写，就先等。
2. defer Unlock：无论后面在哪个return离开，都释放锁。
3. SetWriteDeadline：给这次底层写入设置截止时间。
4. WriteMessage：把消息写入连接，返回写入错误或nil。

10秒截止时间在取得锁之后设置，**不包含等待锁的时间**。它不是整个Send调用严格最多10秒。

返回nil只能说明本次连接写入没有报告错误，不能证明对方页面已经展示，更不能证明对方已读。

## 4. 两种锁不要混淆

| 锁 | 保护对象 | 解决的问题 |
| --- | --- | --- |
| Manager.mu | 用户与连接的map | 登记、删除、查询互相冲突 |
| Client.writeMu | 一条连接的普通消息写入 | 多个发送者同时写同一连接 |

它们不会锁数据库，也不会把所有用户的聊天都变成一次只能一个人发送。不同Client有不同的写锁。

## 5. 第5阶段的登记方式怎样一起升级

当前[manager.go](../../../apps/im/ws/internal/connection/manager.go)的字段是：

```go
connections map[int64]map[*Client]struct{}
```

Add、Remove接收`*Client`，Get返回`[]*Client`。不能只改字段而保留旧方法参数类型。

当前[wsconnecthandler.go](../../../apps/im/ws/internal/handler/wsconnecthandler.go)在Upgrade后创建一次：

```go
client := connection.NewClient(conn)
svcCtx.Connections.Add(userID, client)
defer svcCtx.Connections.Remove(userID, client)
```

handler回给当前用户的普通消息，也使用client.Send。发送logic从Manager取得的target，同样使用target.Send。

所以两条调用路线最终进入同一把锁：

```text
当前用户handler回复 ─┐
                    ├→ 同一Client.Send → 写锁 → WriteMessage
别人给该用户转发 ───┘
```

## 6. 为什么心跳还在用conn.WriteControl

Gorilla允许WriteControl和Close与其他操作并发调用。当前心跳发送的是控制帧，使用WriteControl；聊天、错误响应等普通数据帧统一通过Client.Send。

不要由此推断所有conn方法都可随意并发。当前handler保持一个ReadMessage循环；普通数据写入共享一个Client锁。

Close直接关闭底层连接，不需要等普通写锁。关闭后ReadMessage通常返回错误，handler退出并执行Remove。

Remove本身只移除登记；Close才关闭网络连接。

## 7. 对照文件和调用关系

| 文件 | 本阶段职责 |
| --- | --- |
| connection/client.go | 为单条连接封装写锁、写超时、关闭 |
| connection/manager.go | 登记Client，提供快照 |
| handler/wsconnecthandler.go | 建立Client、登记、回复、清理 |
| logic/sendmessage.go | 后续从Manager取Client并转发 |

参考`apps/im/ws/websocket/connection.go`的连接包装。本项目采用小型Client封装，将登记表锁与网络写锁分开，避免在Manager锁内进行网络IO。

## 8. 自查

- 同一个conn包装成两个Client，为什么不安全？
- Manager.Get返回后还持有Manager锁吗？
- Send返回nil意味着用户已经看过了吗？
- 单连接写锁是否会阻止另一个用户连接发送？

你能回答这些问题，就已理解本阶段核心。不需要先学完Go全部并发知识。

下一阶段：[JSON协议与业务校验](WS-07-JSON协议与业务校验.md)。
