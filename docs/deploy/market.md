# 黑曜交易平台本地部署

> 黑曜已上线。生产操作以 [HY-09 发布与回退](heiyao-hy09.md) 为准，重建 im-ws 需加载组合配置。

## Windows x64 快速体验

如果隔离测试默认端口已占用，在 PowerShell 当前会话设置 `$env:MARKET_CHECK_PORT_OFFSET = '12000'`，再运行 `.\tools\market-local\start.ps1 -Browser`。各测试端口按同一数值偏移，此例的测试页面为 `127.0.0.1:15010`。常规体验入口为 3010。

本地已验证 Go 1.26.7、Node.js 24.19.0、npm、PostgreSQL 17.12 和 Chrome。需要 PowerShell、可用的 Go 和 npm，以及首次下载依赖所需的网络。已提交生成结果，运行不需要 goctl。项目根目录执行以下任一命令。

```powershell
# 推荐，启动黑曜（含站内消息），Ctrl+C 停止
.\tools\market-local\start.ps1

# 单站自检及 Chrome 自动化测试，完成后退出
.\tools\market-local\start.ps1 -Browser

# 轻量模式保留商品咨询和订单提醒，关闭普通好友、群聊及 MongoDB
.\tools\market-local\start.ps1 -Light

# 或启动独立测试环境，执行测试后自动停止
.\tools\market-local\start.ps1 -Check
```

默认启动[黑曜](http://127.0.0.1:3010/)，原 -FullIM 参数仍兼容。本机已放置 MongoDB 8.0.12 可执行文件到 %LOCALAPPDATA%\BaiyunMarket\mongodb-8.0.12\mongod.exe，其他机器可用 BAIYUN_LOCAL_MONGOD 指向自己的 mongod.exe。-Browser 包含完整模式和 -Check，另需已安装 Google Chrome。使用两个浏览器用户分别扮演买卖双方，各自登录一次。卖家发布，买家从详情联系卖家或立即购买。卖家从黑曜“消息”打开商品咨询和订单通知，付款后可模拟交付，买家在“我的订单”确认收货。

打开 [黑曜市场](http://127.0.0.1:3010/)，注册专用测试账号，发布一条带亮点的商品，切换账号后收藏。体验环境复用白云用户服务代码，数据和密钥独立，不能使用线上账号。请勿输入真实游戏密码。没有真实付款或账号交付。

[PowerShell 入口](../../tools/market-local/start.ps1)首次通过 npm ci 安装 web-market 和 tools/market-local 依赖，编译轻量模式 10 个或完整模式 13 个程序至 bin/market-local（自检使用 bin/market-check）。[启动器](../../tools/market-local/start.cjs)依次初始化独立 PostgreSQL、应用[用户表](../../apps/user/rpc/models/user.sql)和[商品表](../../apps/account/rpc/models/account.sql)、应用[咨询表](../../apps/account/rpc/models/inquiry.sql)、[营销表](../../apps/promotion/rpc/models/promotion.sql)、[交易表](../../apps/trade/rpc/models/trade.sql)与社交表、拉起用户、商品、营销和交易 RPC/API、社交 RPC 及 im-ws，再启动 Vite 并请求分页接口。完整模式额外初始化带认证的独立 MongoDB，启动社交 API、IM RPC/API，消息组件随 web-market 一起构建。只监听本机。没有 Redis、Kafka、Nacos、Elasticsearch 依赖。脚本仅支持 Windows x64，勿在 Linux 或 WSL 执行。

| 服务 | 体验端口 | 单独运行的示例端口 |
| --- | --- | --- |
| PG | 25471 | 由 DSN 指定 |
| 用户 RPC / API | 28080 / 28888 | 8080 / 8888 |
| 商品 RPC / API | 28083 / 28892 | 8083 / 8892 |
| 营销 RPC / API | 28084 / 28893 | 8084 / 8893 |
| 交易 RPC / API | 28085 / 28894 | 8085 / 8894 |
| 社交 RPC / API | 28081 / 28889（API 仅完整模式） | 8081 / 8889 |
| IM WebSocket | 28890 | 8890 |
| IM RPC / API | 28082 / 28891（仅完整模式） | 8082 / 8891 |
| MongoDB | 27081（仅完整模式） | 由 Mongo.Url 指定 |
| 黑曜统一前端 | 3010 | 3010 |

[自检端口](../../tools/market-local/ports.cjs)为体验端口加 10000，例如页面 13010、PG 35471、MongoDB 37081，支持与体验同时运行。数据目录分别为 %LOCALAPPDATA%\BaiyunMarket\demo 和 test。各自持久化，自动检查会新增测试用户和软删除的商品。完整模式的普通聊天数据在对应目录的 mongo 子目录，日志在 mongo.log。MongoDB 仅绑定回环地址，脚本使用本地管理账户初始化，应用账户只有 market_im 库读写权限。db-password、mongo-password 和 mongo-admin-password 为本机随机生成的数据库凭据，禁止上传整个目录。启动时生成随机 JWT 密钥，停机后旧令牌无效，重启后重新登录。测试启动器使用本机数据库管理员初始化，仅供开发。请用 Ctrl+C 正常停止后再启动，强制终止可能留下子进程和临时配置。

## 使用已有的本地服务

在已有独立测试库按 [PostgreSQL 指南](postgresql.md) 配置连接。先备份，使用只访问商品库的角色；在目标库依次执行下方四份建表 SQL。示例命令需要 psql 和预先提供的 PGHOST、PGPORT、PGUSER、PGDATABASE，认证使用本地密码文件或交互提示。不要把密码写到命令行。

```powershell
psql -v ON_ERROR_STOP=1 -f apps/account/rpc/models/account.sql
psql -v ON_ERROR_STOP=1 -f apps/account/rpc/models/inquiry.sql
psql -v ON_ERROR_STOP=1 -f apps/promotion/rpc/models/promotion.sql
psql -v ON_ERROR_STOP=1 -f apps/trade/rpc/models/trade.sql
# 另行启动用户、社交及消息服务，按下文注入配置，分七个终端在根目录执行
go run ./apps/account/rpc -f apps/account/rpc/etc/account.example.yaml
go run ./apps/account/api -f apps/account/api/etc/account.example.yaml
go run ./apps/promotion/rpc -f apps/promotion/rpc/etc/promotion.example.yaml
go run ./apps/promotion/api -f apps/promotion/api/etc/promotion.example.yaml
go run ./apps/trade/rpc -f apps/trade/rpc/etc/trade.example.yaml
go run ./apps/trade/api -f apps/trade/api/etc/trade.example.yaml
npm.cmd run dev --prefix web-market
```

商品 RPC 从 BAIYUN_ACCOUNT_POSTGRES_DSN 读取 pgx 连接串，从 UserRpc.Endpoints 连接用户服务。商品 API 从 BAIYUN_ACCOUNT_JWT_SECRET 读取与本地 user-api Auth.AccessSecret 相同的密钥，通过 AccountRpc.Endpoints 调用 RPC。用本机安全环境注入，配置示例不含凭据。前端可用 MARKET_USER_API、MARKET_API 覆盖代理目标。若单独安装前端先执行 npm.cmd ci --prefix web-market。不要混用自检端口、线上用户和本地商品。容器内 127.0.0.1 指向容器自身，容器部署须改为私网服务名并限制 RPC 入站。未改线上 Compose。

## 营销管理与接入

一键启动时自动建表并注册专用运营用户。首次启动体验模式后，在本机私下查看 `%LOCALAPPDATA%\BaiyunMarket\demo\promotion-admin.json` 的 phone 和 password，用它登录市场，进入“优惠券 → 活动管理”。用另一浏览器会话注册普通用户领取或兑换，在已上架商品详情试算。自检使用 test 子目录，新增的测试活动及领取记录仅保存在自检库。保护本地账号文件与同目录 promotion-code-key，勿分享或提交。

单独运行时先按 [PostgreSQL 文档](postgresql.md)准备本机数据库与 psql 连接环境，执行上方建表命令。用安全的环境变量注入下列配置。

- [营销 RPC](../../apps/promotion/rpc/etc/promotion.example.yaml) 使用 BAIYUN_PROMOTION_POSTGRES_DSN 连接建表的数据库。BAIYUN_PROMOTION_ADMIN_IDS 为逗号分隔的白云用户正整数 ID，留空不开放管理。UserRpc 和 AccountRpc 指向同环境服务。RPC 信任 API 验证过的身份和兑换序号，只允许受信服务访问。
- [营销 API](../../apps/promotion/api/etc/promotion.example.yaml) 的 PromotionRpc 指向营销 RPC。BAIYUN_PROMOTION_JWT_SECRET 与 user-api 一致，BAIYUN_PROMOTION_CODE_KEY 为独立、稳定且至少 32 字节的随机密钥。不要记录兑换请求和响应。多实例须共用同一签名密钥，换密钥会使旧的未兑换码失效。与数据库同步备份并单独保护密钥。
- MARKET_PROMOTION_API 指向营销 API。将 /api/user-coupons、/api/coupons、/api/codes 转给营销 API，第一条要优先于 /api/user。登录后检查 /api/coupons/list 返回 list 和 admin。管理被拒时核对 ID 和登录环境，旧码无效时核对签名密钥、兑换记录及活动时间。回退时先撤销页面入口和代理，再停营销服务，保留两张表和密钥。详见[营销开发说明](../development/heiyao-promotion.md)。

## 模拟交易与消息

[交易 RPC](../../apps/trade/rpc/etc/trade.example.yaml) 使用 BAIYUN_TRADE_POSTGRES_DSN，与商品和营销必须访问同一数据库、同一套表。交易用户需读写订单与通知、读商品和券规则并更新商品和用户券，具有相关序列权限。重新执行 account.sql、promotion.sql 补充 reserved_order_id、locked_order_id，再建 trade_order、trade_notice。先升级商品和营销服务再开放交易，避免旧服务绕过锁定标记。PaySeconds 默认 900，范围 3 至 86400 秒。UserRpc 指向用户服务。[交易 API](../../apps/trade/api/etc/trade.example.yaml) 读取 BAIYUN_TRADE_JWT_SECRET，与用户登录密钥一致，TradeRpc 指向交易服务。API 和内网 RPC 均不应记录登录令牌。

给 im-ws 注入 BAIYUN_IM_TRADE_DSN，使用同库独立长连接，允许读取 trade_notice 和 trade_order，建议仅授予事件 ID、订单 ID、状态及买卖双方 ID 的列读取权限。连接须支持 LISTEN，不使用按事务轮换的连接代理。缺少配置时仅能通过 HTTP 查询订单历史。若没有提醒，先检查 /api/orders/notices 的登录态、WebSocket 连接、该库连接权限和监听重连日志。通知只携带事件 ID，停机后历史仍可查询。超时未释放时检查 trade-rpc 扫描日志、数据库时间与订单锁定记录。

## 已有 IM 服务接入

沿用 [WebSocket 部署配置](im-websocket.md) 的 SocialRpc、Mongo、Auth，按 [WS 模板](../../apps/im/ws/etc/im.example.yaml) 在实际配置增加 AccountRpc.Endpoints 指向商品 RPC，使用已有聊天能力时 InquiryOnly 保持 false。AllowedOrigins 加入黑曜的精确来源（体验为 http://127.0.0.1:3010），确保用户、商品、社交、IM 的 JWT 密钥及身份库一致。仅本机轻量模式用 InquiryOnly=true 跳过 Mongo，必须配置商品 RPC、社交 RPC，关闭 Kafka，禁用普通消息。

统一站点将 /api/inquiries 转发给商品 API，将 /ws 连同查询参数、Origin、Upgrade 和子协议转发给同一个 im-ws 实例。开发代理使用 MARKET_WS、MARKET_API、MARKET_USER_API、MARKET_SOCIAL_API、MARKET_IM_API、MARKET_PROMOTION_API 和 MARKET_TRADE_API，分别配置同一环境的本地服务。/api/orders 转发交易 API，/api/social 和 /api/im 分别转发社交和消息 API。npm.cmd run build --prefix web-market 生成唯一前端目录 web-market/dist，无需单独部署聊天登录页。生产使用 HTTPS/WSS，禁止暴露 RPC、数据库和 Vite。若撤回此次改动，先回退前端，再移除 AccountRpc 和新增路由，保留历史表与已有 Mongo 数据。

## 验证、维护和回退

```powershell
Invoke-RestMethod http://127.0.0.1:3010/api/game-account-info/page
Get-NetTCPConnection -State Listen -LocalPort 3010,25471,27081,28080,28888,28083,28892,28084,28893,28085,28894,28081,28889,28082,28891,28890
Get-Content "$env:LOCALAPPDATA\BaiyunMarket\demo\postgres.log" -Tail 30
```

预期分页返回 total、pages、list。已实测 -Browser 的 44 次商品 HTTP 检查、84 次咨询与 IM 检查、169 次营销和 96 次交易 HTTP 检查及三条单站 Chrome 流程。确认测试端口均已释放，MongoDB 和 PG 停止。未连接生产库。端口冲突时先核对所属进程。连接失败检查 PG 日志、DSN 和服务顺序，401 检查令牌有效期及双方密钥。体验脚本不输出服务请求日志，需诊断时单独前台运行并保护敏感信息。升级前正常停库，备份整个对应目录并保护访问权限；同一 PG 大版本可以在隔离目录恢复验证。线上另做 pg_dump 和恢复演练。回退先禁止新下单，待未付款订单释放、已付款订单完成后备份并核对锁定状态，再撤回统一前端、代理和交易进程。存在未处理的交易时保留超时扫描和锁定保护。保留商品、咨询、营销、订单和通知表。
