# 阶段3：群消息如何从一个人发给多人

建议先读 `apps/im/ws/internal/types/message.go`，再读 `logic/message.go`、`logic/sendmessage.go`、`logic/sendgroupmessage.go`，最后看 `connection/client.go`。

## 浏览器提交什么

私聊继续使用：

```json
{"toUserId":17,"content":"你好"}
```

群聊改为：

```json
{"groupId":9,"content":"大家好"}
```

两种目标只能指定一个，负数目标、空正文、超过1000字符均拒绝。发送人仍从WS握手确认的身份取得，JSON不能指定fromUserId。

同一个WebSocket读循环仍调用 `SendChatMessage`。它先统一校验；groupId大于0则分发给 `SendGroupMessage`，否则走原双向好友私聊逻辑。

## SendGroupMessage的步骤

1. 使用5秒context调用社交RPC.GetGroupRecipients，验证发送人是当前正常群的成员。
2. 再检查返回成员中确有发送人、人数1至100，拒绝异常快照。
3. 保存一条ChatLog，设置GroupID、FromUserID、Content、SentAt，ConversationID为 `group_9`，ToUserID为0。
4. 保存成功才编码和推送，保存失败不伪造发送成功。
5. 从 `Connections.Get(memberID)` 取每个其他成员的全部连接，使用最多8个工作goroutine广播。
6. 等待本次广播结束，向发送人当前连接回复同一条消息ID及delivery。

接收方报文类似：

```json
{"type":"group_chat","id":"服务器生成的消息ID","groupId":9,"fromUserId":16,"toUserId":0,"content":"大家好","sentAt":1792400000}
```

发送方回复另外带 `delivery`。`stored` 表示已经入库；`forwarded`只表示至少一条其他成员的在线连接写入成功，不代表所有人收到或读过。

## 为什么仍要循环连接

```text
16给群9发一条消息
  17的页面A ← 同一条消息
  17的页面B ← 同一条消息
  18的页面A ← 同一条消息
```

成员列表回答“发给哪些用户”，Manager回答“每个用户有哪些在线页面”。消息保存仍只有一条，不能为每个人分别生成不同消息ID。

当前发送人只通过当前发送连接取得回复，暂不主动同步到发送人自己的其他页面；那些页面可通过群历史查询恢复。其他成员的多页面均推送。

## goroutine、channel、锁和原子计数各保护什么

`jobs`是待推送连接队列，8个goroutine从中取连接。它们并发处理不同连接，避免某个慢客户端令100位成员依次等待。

Client里的writeMu仍保护“同一条连接一次只能写一条普通消息”。新 `SendContext` 使用TryLock配合context，等待锁的时间也受到截止时间限制；拿到锁后，写截止时间不晚于context截止时间。否则只限制真正WriteMessage的10秒，还可能无限等待前面的写锁。

广播单独使用5秒context，排队和写入都受其限制。等待锁超时不说明连接已经坏了，不直接关闭；实际写入失败时关闭失效连接。成功次数由atomic.Int64累加，避免8个工作任务同时修改普通整数造成竞争。它是连接写成功次数，不是入群次数或已读人数。

## 离线和一致性边界

离线成员没有连接，在线推送不会发生，但消息已在Mongo里，回来后可查看历史。本版不做自动补推、可靠ACK或客户端请求ID去重；结果未确认时不应盲目重发，否则可能保存两条消息。

Manager只知道本进程内的连接，当前部署必须使用一个WS实例。跨机器多WS实例的成员转发需要路由或消息中间件，不能通过复制这个内存map实现，本版没有加入。
