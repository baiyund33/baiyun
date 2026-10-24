# 阶段0：先把群聊想成一个房间

假设16创建了群9，邀请17和18。你可以把群理解成一个房间：

- 群表记录“房间9叫什么、谁是房主、是否已经解散”。
- 成员表记录“16、17、18现在有资格进入房间9”。
- Mongo记录“谁在房间9说过什么”。
- WebSocket连接是服务器与每个浏览器之间的通道，不是群本身。

一个用户加入10个群，仍然可以只使用当前页面的一条WebSocket连接；发消息时通过groupId区分目标群。不会每加入一个群就必须建立一条新连接。

## 三个服务各做什么

| 位置 | 实际职责 |
| --- | --- |
| `apps/social/rpc` | 群资料、成员和权限，访问MySQL |
| `apps/social/api` | 浏览器群管理HTTP入口，从JWT取得操作者 |
| `apps/im/ws` | 验证发送资格、保存群消息、通过连接管理器推送 |
| `apps/im/rpc` | 验证历史查询资格，读取Mongo历史 |
| `apps/im/api` | 历史查询HTTP入口，从JWT取得阅读者 |
| `web` | 创建/邀请/退出/解散界面，复用现有WS连接发送群消息 |

## 创建群走哪条路

```mermaid
sequenceDiagram
 participant B as 浏览器
 participant A as social API
 participant R as social RPC
 participant U as 用户RPC
 participant D as MySQL
 B->>A: POST /api/social/groups + JWT
 A->>R: CreateGroup(userId,name,memberIds)
 R->>U: GetUsers校验用户存在
 R->>D: 检查双方好友关系
 R->>D: 事务：插入群、群主成员、受邀成员
 D-->>R: 同时提交
 R-->>A: 群资料
 A-->>B: JSON响应
```

## 群消息走哪条路

```text
16的页面发送 {groupId:9, content:"大家好"}
  → wsconnecthandler.go读取JSON，发送人仍取握手身份16
  → SendChatMessage识别群目标
  → SendGroupMessage调用社交RPC.GetGroupRecipients
  → 确认16仍是成员，取得当前成员16、17、18
  → Mongo保存一条记录，conversationId=group_9
  → 查询17与18各自的连接，向它们推送同一条JSON
  → 给16当前连接回复保存/推送结果
```

请注意：保存一条消息与向几个连接推送，是两件不同的事。17有两个页面，18有一个页面，服务器保存一次，但可能向三条接收连接分别写入。

## 当前权限约定

仅群主可邀请、解散；普通成员可退出；群主必须通过解散结束群，暂不支持转让。新成员允许查看这个群既往历史，退出后不再允许发起新的群历史查询。已经下载到浏览器的内容无法通过退群撤回。

成员资格在请求检查时读取快照。检查后另一个请求退群或解散，不保证能撤回已经进入保存/推送流程的消息；退出完成后再发起的新请求会被拒绝。这是首版的明确一致性边界，不把一次权限检查描述成跨MySQL、Mongo和网络的全局事务。
