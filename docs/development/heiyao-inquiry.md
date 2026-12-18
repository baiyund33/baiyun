# HY-06 黑曜商品咨询与站内消息

买家在黑曜商品详情点“联系卖家”，卖家在黑曜“消息 → 查看商品咨询”回复，轻量模式直接点“商品咨询”。两人无需互加好友。身份由白云签发的 JWT 确认，聊天双方不能由请求体指定。[黑曜单站启动](../deploy/market.md)已验证，已随 [HY-09](../deploy/heiyao-hy09.md) 上线。

## 参考与工程入口

对照 go-zero-im/easy-im-master/go-im/apps/im 下的 ws/ws/ws.go、ws/internal/config/config.go、ws/internal/svc/servicecontext.go、rpc/im.proto、rpc/internal/logic/getchatloglogic.go 和 model/chatlogmodel.go。沿用会话与历史分离的设计。原黑曜 heiyao-vue/src/views/game/index.vue 提供商品详情，本版从白云项目内的 [Vue 详情](../../web-market/src/App.vue) 对接同一身份体系。

核对 goctl 1.10.2 及 rpc protoc、api go 帮助，备份并检查原目录后，在项目根目录实际执行以下命令。检查了生成的 account 包、accountclient、server、routes、types、logic，原入口、配置及手写商品逻辑保留。

```powershell
goctl rpc protoc apps/account/rpc/account.proto --go_out=apps/account/rpc --go-grpc_out=apps/account/rpc --zrpc_out=apps/account/rpc --name-from-filename
goctl api go --api apps/account/api/account.api --dir apps/account/api
```

## 消息链路与数据

1. Vue 和 [站内消息组件](../../web/src/components/DesktopWorkspace.tsx) 调用 [openInquiries](../../web/src/inquiry/panel.ts)。咨询窗口使用 /ws?scope=inquiry，沿用 baiyun 子协议和登录令牌。服务端检查来源、签名及有效期，到期关闭连接。令牌不放查询串。咨询连接只允许发送咨询，另可接收订单提醒，普通 /ws 仍能接收咨询通知。客户端用消息 ID 去重。
2. [wsConnectHandler](../../apps/im/ws/internal/handler/wsconnecthandler.go) 登记连接，SendChatMessage 验证商品、会话、个人、群四种目标中只有一个正整数。[sendInquiry](../../apps/im/ws/internal/logic/inquiry.go) 以握手身份调用 [Account.SendInquiry](../../apps/account/rpc/account.proto)。不配 AccountRpc 时咨询关闭，普通好友和群聊仍走原服务。
3. [SendInquiryLogic](../../apps/account/rpc/internal/logic/sendinquirylogic.go) 校验真实发送者及正文。首条按商品和登录买家建立唯一会话，禁止自询。之后可按 threadId 回复。消息去首尾空白后为 1 至 1000 字符。以发送者为范围在数据库串行检查最近 10 秒已提交条数，满 20 条就拒绝。
4. [Store.SendInquiry](../../apps/account/rpc/models/inquiry.go) 在同一 PostgreSQL 事务中锁定商品和会话，校验仍在售、未删除、卖家与会话一致、双方未屏蔽，从另一方身份推导收件人。写消息及更新最后消息 ID 一同提交。参见[建表脚本](../../apps/account/rpc/models/inquiry.sql)。market_inquiry 是会话，market_inquiry_message 是正文。普通聊天继续写 MongoDB，咨询不进入好友列表、已读统计或 Kafka 链路。
5. 提交后向对方普通 IM 和咨询连接推送 type=inquiry。发送端回执 forwarded 表示至少一条在线连接写入成功，stored 表示只确认保存，均不代表已读。下架、软删除或任一方屏蔽后保留原历史，禁止新消息。任一方只能修改自己的屏蔽位。商品重新上架且双方都未屏蔽时恢复发送。

## 接口示例

首条 WS 帧示例为 {"inquiryAccountId":12,"content":"还在吗？"}。回复为 {"inquiryId":3,"content":"还在"}。示例回执如下，ID 和时间仅作示意。

```json
{"type":"inquiry","id":7,"threadId":3,"accountId":12,"fromUserId":18,"toUserId":16,"content":"还在吗？","sentAt":1797465600,"delivery":"stored"}
```

[HTTP 路由](../../apps/account/api/account.api) 都要求白云 Bearer 登录。API 从 userId 读取调用者，RPC 仅供可信内网。

| 方法和路径 | 返回 |
| --- | --- |
| GET /api/inquiries?before=0 | 本人参与的会话，最近消息倒序，每页 30 条，下一页用最后一条 latestId |
| GET /api/inquiries/history?threadId=3&before=0 | thread 与 messages，消息倒序，每页 50 条，下一页传最小消息 ID |
| GET /api/inquiries/history?accountId=12 | 只查当前买家与该商品的会话，未发起时返回 404。与 threadId 互斥 |
| PUT /api/inquiries/3/block | 传 {"blocked":true} 或 false，返回更新后的会话 |

HTTP 401 表示登录失效，404 隐藏非成员会话。WS 返回 type=error 时不显示发送成功。发送结果不明时刷新历史核对，不自动重发。未实现跨实例即时广播、可靠已读回执和附件。当前新消息标记为在线提醒，离线记录通过收件箱查询。卖家下架后，已打开的旧窗口会在刷新时显示只读，服务端立即执行限制。

## 验证

Windows x64，Go 1.26.7，PostgreSQL 17.12，MongoDB 8.0.12，Node 24.19.0，Chrome。以下在项目根目录通过。

```powershell
go test ./apps/account/... ./apps/user/... ./apps/social/... ./apps/im/...
go vet ./apps/account/... ./apps/im/ws/...
npm.cmd run build --prefix web
npm.cmd run build --prefix web-market
.\tools\market-local\start.ps1 -Browser
```

44 次商品 HTTP 检查和 [84 次咨询及 IM 检查](../../tests/account/inquiry.e2e.cjs) 通过，覆盖冒用身份、非成员、不同商品和买家、屏蔽、跨连接限流、离线补读、分页、删除下架、真实好友申请与解除、群聊及历史隔离。仅咨询窗口在线时，普通私聊回执为 stored。[Chrome 脚本](../../tests/account/inquiry.browser.cjs) 实测 390 像素宽买家发送、同站卖家消息提醒与回复、屏蔽解除、刷新和只读。测试环境关闭 Kafka，未测多实例或生产环境。

## 商品咨询工作台

2026-12-18 本地商城的「联系卖家」从 `App.vue` 将商品传给 `Messages.vue`，在原 `DesktopWorkspace.tsx` 中切换到商品咨询。`InquiryWorkspace.tsx` 负责挂载和卸载复用的 `openInquiries`。咨询列表与聊天历史并列展示，通过现有 `/api/inquiries` 查询和 `scope=inquiry` WebSocket 发送。工作台左侧继续提供好友、群聊、订单和咨询入口。已登录用户也可直接点击商城顶栏「消息」。轻量运行模式继续使用原对话框。

此次修改前端呈现及连接生命周期，复用原咨询授权、屏蔽、只读状态和历史查询。前端构建通过，Chrome 使用本地两个测试账号在 320、390、1366 像素验证双向聊天、提醒、屏蔽解除、历史恢复及商品下架后只读。更新了浏览器脚本，完整隔离回归本轮未重跑。尚未发布生产。
