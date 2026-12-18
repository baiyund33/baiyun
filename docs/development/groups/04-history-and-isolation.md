# 阶段4：群历史与私聊如何隔离

主要文件：

- `apps/im/models/chatlogtypes.go`：新增GroupID。
- `apps/im/models/chatlogmodel.go`：私聊最近会话排除groupId大于0的记录，历史仍复用ListByConversation。
- `apps/im/rpc/internal/logic/listgrouphistorylogic.go`：成员校验与群游标查询。
- `apps/im/api/internal/logic/listgrouphistorylogic.go`：JWT身份到RPC及JSON映射。

## 为什么不能只用群ID数字

用户9与群9不是同一对象。私聊16和17的会话ID是 `16_17`；群9是 `group_9`。加前缀后，就不会把群9误认为用户9。

Mongo仍使用chat_log集合，一条群消息有：

| 字段 | 群消息含义 |
| --- | --- |
| `_id` | 这条消息的唯一ID，所有接收者看到同一个 |
| `conversationId` | 例如group_9，便于历史过滤 |
| `groupId` | 群9，用于明确类型和前端路由 |
| `fromUserId` | 实际发送人16 |
| `toUserId` | 0，群消息没有唯一接收用户 |
| `content/sentAt` | 正文与服务器发送时间 |

Go的GroupID标签有omitempty，所以旧私聊不会因为增加结构体字段被改写，新私聊也不会保存正数groupId。

## 为什么要修改私聊最近会话聚合

原查询会找“fromUserId等于本人或toUserId等于本人”的记录，群消息的发送人也符合。如果不排除，自己发送的群消息会被当作与用户0的私聊，引发错误。

目前 `$match` 增加 `$nor: [{groupId: {$gt: 0}}]`：排除正数群ID，同时保留没有groupId的旧记录和groupId为0的私聊。前端单聊摘要/缓存也显式忽略groupId大于0的WS消息。

## 查询流程

```text
GET /api/im/groups/9/messages?limit=20&beforeId=...
  → API从JWT取本人ID
  → RPC ListGroupHistory校验ID、数量和游标
  → SocialRpc.GetGroupRecipients校验本人仍在正常群内
  → ChatLogModel.ListByConversation(group_9,beforeId,limit+1)
  → 截取本页，返回下一页游标和hasMore
```

非成员在Mongo查询之前就被拒绝。不能因为知道group_9或一条消息ID，就跳过权限检查直接读历史。

前端向上滚动复用useChatHistory，群分支使用listGroupHistoryApi；响应校验检查同一群ID、ToUserId为0、发送人有效以及消息ID倒序推进，拒绝混群或把私聊放进群页。

## 已读为什么不照搬

单聊一条消息只有一个接收人，ReadAt足以表示该接收人是否阅读。群里有99个接收人，只有一个ReadAt无法区分谁看过。本版群界面不调用单聊/read接口、不展示虚假的群“全员已读”，也不把群消息加进私聊未读徽标。

未来可另外设计按成员保存的阅读状态、已读位置或回执，但需要同时定义新成员历史可见、离群、重入群等产品规则，不能只加一个bool。
