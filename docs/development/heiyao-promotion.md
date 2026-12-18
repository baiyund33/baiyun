# HY-07 黑曜营销服务

2026-12-17 本地通过。白云用户登录[黑曜市场](../deploy/market.md)后，从“优惠券”进入领券中心、兑换及券包，运营账号还可管理活动。商品详情“领券与优惠试算”展示单件商品的预计支付金额。试算不占库存、不标记券已用，[HY-08 模拟交易](heiyao-trade.md)已接入下单锁券、付款核销及取消释放。

## 参考与取舍

以 heiyaoCode 为根，核对 heiyao/hy-promotion 的 src/main/java/com/heiyao/promotion 下 PromotionApplication、controller、config/PromotionConfig、service/impl 下的 CouponServiceImpl、UserCouponServiceImpl、ExchangeCodeServiceImpl、DiscountServiceImpl，以及 discount 下四个折扣策略、handler/CouponIssueTaskHandler、PromotionMqHandler、mapper 与 src/main/resources/mapper/UserCouponMapper.xml、bootstrap 配置。页面参考 heiyao-vue/src/api 的 coupon.js、user-coupon.js、code.js。

保留券型、分类、发放与使用时间及兑换流程。Go 版用数据库时钟判定状态，直接在同一 PostgreSQL 事务内写入领取记录和发放数量，无需调度器、Redis 锁和异步发券队列。前端只报商品和用户券 ID，避免使用客户端传入的价格或其他用户的券。未导入旧库或兼容旧兑换码。

## 骨架和调用

在项目根目录使用 goctl 1.10.2，核对版本和命令帮助后，先写 [RPC 协议](../../apps/promotion/rpc/promotion.proto)及 [HTTP 定义](../../apps/promotion/api/promotion.api)，分别生成服务。以下为生成记录，运行已生成服务无需再次生成。

```powershell
goctl rpc protoc apps/promotion/rpc/promotion.proto --go_out=apps/promotion/rpc --go-grpc_out=apps/promotion/rpc --zrpc_out=apps/promotion/rpc --name-from-filename
goctl api go --api apps/promotion/api/promotion.api --dir apps/promotion/api
```

核对 api、rpc 下的 promotion.go、etc、internal/config、svc、logic、handler 或 server 与 RPC 客户端。两端 ServiceContext 分别初始化 RPC 客户端和签名密钥、用户与商品客户端和数据库连接池。以下路径相对 apps/promotion。

1. web-market/src/App.vue 打开 Promotion.vue，Vite 分流至 API。JWT 是登录令牌，API 校验后由 api/internal/logic/helpers.go 的 actor 取出白云 ID。rpc/internal/logic/rules.go 的 authorize 再核对用户和管理权限。仅受信 API 能访问 RPC。
2. SaveDraft、DeleteDraft、Issue、Pause 调用 rpc/models/store.go 的条件写入，仅草稿可改删。ListCoupons 通过 rpc/models/query.go 计算草稿、待开始、发放中、已结束或已领完、暂停状态（1 至 5）。暂停只阻止新领取，恢复沿用原时间与余量。
3. CodesLogic.Codes 经 ListCodes 分页查询活动序号。签名是用独立密钥对活动与序号做 HMAC-SHA256，截取 128 位并编码。只有运营能读取未兑换码，已兑换项仅返回序号与状态。redeem 先验签，RPC 和数据库只接收活动 ID 和序号。
4. Claim 调用 Store.Claim，SELECT FOR UPDATE 让同一活动的并发请求按顺序检查数据库当前时间、渠道、序号、库存和个人累计限额。[建表脚本](../../apps/promotion/rpc/models/promotion.sql)中 promotion_coupon 保存活动，promotion_user_coupon 保存领取人、有效期及兑换序号，活动与非空序号联合唯一。插入和发放计数一起提交，失败回滚。预检不占码，兑换时重新检查。
5. QuoteLogic.Quote 调用商品 GetAccount 确认上架、分类和价格，Store.Eligible 筛选本人有效未用券，分类精确匹配。自动选券从每个活动取最早到期的一张，discount.go 的 quote 与 apps/promotion/pricing.Saving 比较单张及两个不同活动的两种顺序，等额优先少用券。手选按传入顺序，每次按剩余价重算门槛。重复活动、越权、过期、下架或未达门槛均不能强行优惠。双券遍历的工作量随活动数平方增长，尚无大规模压测。

## HTTP 约定

所有路由需白云登录，分别以 /api 为前缀。分页 pageNo 从 1 开始，pageSize 默认 20，上限 100。

| 操作 | 方法与相对路径 |
| --- | --- |
| 运营草稿、详情与分页 | POST /coupons，GET、PUT、DELETE /coupons/:id，GET /coupons/page |
| 发放、恢复、暂停、查看兑换码 | PUT /coupons/issue，PUT /coupons/:id/pause，GET /codes/page?couponId=1 |
| 公开活动、领取与券包 | GET /coupons/list，POST /user-coupons/:id/receive，GET /user-coupons/page |
| 预检和兑换 | POST /user-coupons/check 或 /user-coupons/exchange，请求体 {"code":"<兑换码>"} |
| 自动和手动试算 | POST /user-coupons/available 或 /user-coupons/discount |

草稿示例为 `{"name":"满百减十","discountType":4,"thresholdAmount":10000,"discountValue":1000,"totalNum":50,"userLimit":1,"obtainWay":1,"scopes":[]}`，返回如 `{"id":7}`。obtainWay 为 1 公开、2 兑换，空分类适用全部。金额用整数分，券型 1 每满减、2 折扣（80 表示八折，优惠向下取整）、3 无门槛、4 满减。maxDiscountAmount 为 0 时无额外上限，实付最低为 0。

发放传 id、issueEndTime 以及 termDays（领取后 1 到 3650 天）或 termBeginTime 和 termEndTime。时间为 Unix 秒，包含起点、排除终点。省略 issueBeginTime 立即开始。固定有效期截止不得早于发放结束。恢复传 `{"id":7,"issueEndTime":0}`。券包 useStatus 为 0 未生效、1 可用、2 已用、3 过期、4 订单锁定。

自动试算传 `{"accountId":42}`，返回 best 和单券 options。手选传 `{"accountId":42,"userCouponIds":[19]}`，19 是领取记录 ID。以原价 120 元为例，响应如下。

```json
{"best":{"accountId":42,"originalFen":12000,"discountFen":1000,"payableFen":11000,"userCouponIds":[19],"names":["满百减十"]},"options":[]}
```

## 实测

按[本地部署](../deploy/market.md)准备环境。在根目录执行 go test ./apps/promotion/...、go vet ./apps/promotion/...、npm.cmd run build --prefix web-market 和 `.\tools\market-local\start.ps1 -Browser`。单测覆盖金额、顺序、时间边界及验签。[接口测试](../../tests/promotion/promotion.e2e.cjs)在真实本地 PG 通过 169 次检查，8 人抢 3 张发出 3 张，同人限领 2 张并发 24 次成功 2 次，同码并发 16 次成功 1 次。[Chrome 测试](../../tests/promotion/promotion.browser.cjs)通过运营发放、暂停恢复、领取、兑换、券包、手机宽度与商品试算。[生产已发布](../deploy/heiyao-hy09.md)，未指定运营管理员。
