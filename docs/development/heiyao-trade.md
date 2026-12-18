# HY-08 黑曜模拟交易与站内消息

## 用户流程

黑曜只有一个前端入口。卖家发布商品，买家在商品详情点“立即购买”，使用最优方案、手选至多两张不同活动券或选择“不用券”。提交后在“我买的”模拟付款，卖家在“消息 → 订单通知 → 查看订单”模拟交付，买家确认收货。双方还可从“我的订单”直接打开同一交易中心。全程不收取资金、不传输游戏凭据。咨询记录只对原会话成员可见，商品占用或已售时只读。

## 源码与生成

对照 heiyaoCode/heiyao/hy-trade 的 pom.xml 和 src/main/java/com/heiyao/trade 下 TradeApplication.java、controller/OrderController.java、service/IOrderService.java、service/impl/OrderServiceImpl.java、mapper/OrderMapper.java、domain/po/Order.java。Java 入口配置 Mapper 扫描与 Feign，控制器只有 /orders，服务与 Mapper 仅继承通用 CRUD，未找到独立运行配置或已实现的支付流程。Go 保留订单关联、金额、时间和状态 1 至 5，补齐模拟交易，未做状态 6 评价。

项目根目录核对 goctl 1.10.2 和两条命令的 -h，写 [trade.proto](../../apps/trade/rpc/trade.proto) 和 [trade.api](../../apps/trade/api/trade.api) 后执行以下生成命令。已检查 etc、入口、internal/config、svc、server、logic、handler、类型和 tradeclient。运行时无需重新生成。

```powershell
goctl rpc protoc apps/trade/rpc/trade.proto --go_out=apps/trade/rpc --go-grpc_out=apps/trade/rpc --zrpc_out=apps/trade/rpc --name-from-filename
goctl api go --api apps/trade/api/trade.api --dir apps/trade/api
```

## 请求、状态和事务

API 从登录令牌读取身份，rpc/internal/logic 中的 auth 调用 User.GetUser。RPC 信任内部调用方，必须限制入站。交易服务通过 pgstore 连接与商品、营销相同的 PostgreSQL 数据库。以分为单位保存金额，以 Unix 秒记录时间。

| HTTP | RPC | 参数与返回 |
| --- | --- | --- |
| POST /api/orders | Create | accountId、originalFen、expectedFen、requestId、可选 userCouponIds。返回订单 |
| POST /api/orders/:id/action | Change | action 可为 pay、ship、confirm、cancel，返回最新订单 |
| GET /api/orders | Orders | 可选 role 为 buyer 或 seller，id 精确定位订单，before 指定上页最末订单 ID |
| GET /api/orders/notices | Notices | 相同过滤条件，before 使用通知 ID。两种列表均按 ID 倒序，每次最多 30 条 |

例如请求 `{"accountId":42,"originalFen":10000,"expectedFen":9500,"userCouponIds":[19],"requestId":"demo_20261217_001"}`。成功响应节选为 `{"id":8,"accountId":42,"originalFen":10000,"discountFen":500,"payableFen":9500,"status":1}`。买家向 /api/orders/8/action 提交 `{"action":"pay"}` 后状态变为 2。非参与人查询只得到空列表，操作返回 404，参与人角色错误返回 403，价格变化或非法状态转换返回 409。

1. [Store.Create](../../apps/trade/rpc/models/create.go) 对同买家的请求加事务锁。同一 requestId 重试返回原订单，参数变化则拒绝。锁住仍在售商品，拒绝自购，按用户券 ID 排序取得行锁，再按选券顺序复用 [pricing.Saving](../../apps/promotion/pricing/saving.go)。检查归属、分类、使用期、活动去重与前端确认金额。
2. [trade_order](../../apps/trade/rpc/models/trade.sql) 保存买卖双方、商品标题快照、券 ID、原价和应付金额。同商品最多一笔未关闭订单，包含已完成订单。创建时将 market_account 暂置为 0 并设置 reserved_order_id，卖家列表显示状态 4 待付款，编辑和删除被拒绝。用户券设置 locked_order_id，券包显示状态 4，试算排除锁定券。
3. [Store.Change](../../apps/trade/rpc/models/change.go) 锁住订单后读数据库时间。买家从 1 待付款模拟付款到 2 待交付，同时将商品标为 2 已售、写券 used_at 并解除锁定。卖家从 2 模拟交付到 3 待确认，买家从 3 确认到 4 完成。重复成功操作只返回当前状态。买家可在待付款时取消，状态 5，reason 为 cancel，商品重新上架并释放券。
4. StartExpiry 启动时及每秒检查最多 100 笔到期订单。付款截止取 PaySeconds 和券有效期的较早者，到点即关闭，reason 为 timeout。付款路径也校验到期，防止扫描间隔内抢付。释放时不延长券有效期。付款后的退款、真实交付和售后尚未实现。
5. 每次状态变化都在同一事务插入 trade_notice，订单和状态联合唯一。commit 用 PostgreSQL NOTIFY 在提交后发送事件 ID。[StartOrders](../../apps/im/ws/internal/svc/orders.go) 通过 LISTEN 订阅，读持久化记录后只向实际双方推送，例如 `{"type":"order","id":27,"orderId":8,"status":2}`。不接受客户端指定收件人，不写入好友或群聊历史。连接故障时重新监听。推送只作提醒，历史由 [Store.Notices](../../apps/trade/rpc/models/query.go) 按当前用户补查。

## 统一前端

[App.vue](../../web-market/src/App.vue) 管理登录、市场与消息导航。[Messages.vue](../../web-market/src/Messages.vue) 在同一页面挂载原 React 消息组件，使用 Shadow DOM 隔离聊天样式。登录后保持连接，切换市场和消息保留会话，退出时卸载。好友、群聊、商品咨询、订单通知都在站内，没有第二次登录或跨站令牌传递。web/src 保留消息源码供 web-market 引用，旧 web 包的 dev、build、preview 命令转到统一站点。发布目录为 web-market/dist。

[useChat](../../web/src/hooks/useChat.ts) 识别 order 事件。[交易中心](../../web/src/inquiry/orders.ts) 共用同源 API，打开、刷新或收到事件时读取授权数据。新消息标记按用户保存在本浏览器，登录、连接和回到窗口时检查通知，未实现跨设备已读同步。事务之外的实时提示可能延迟，可用列表确认最终状态。

## 验证

按[市场部署](../deploy/market.md)准备 PostgreSQL、MongoDB 与 Chrome。在根目录执行 `go test ./apps/trade/...`、`npm.cmd run build --prefix web-market` 及 `.\tools\market-local\start.ps1 -Browser`。单测覆盖付款截止边界、角色与重试。[真实接口测试](../../tests/trade/trade.e2e.cjs)覆盖抢购、金额篡改、重复请求、锁券和释放、角色越权、通知隔离和离线查询。[浏览器测试](../../tests/trade/trade.browser.cjs)覆盖移动端下单、卖家在站内消息交付、确认收货及刷新。实测记录见[当日任务](../tasks/2026-12-17.md)。[生产已发布并只读验收](../deploy/heiyao-hy09.md)，未验证多实例或真实支付。
