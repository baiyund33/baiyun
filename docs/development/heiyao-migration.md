# HY-09 数据边界与迁移验证

2026-12-17 按用户决定，原有 IM 用户 ID、登录凭据、社交关系和消息原位保留。黑曜商品、收藏、咨询、券、订单及通知从空表开始。桌面三份导出只做本机隔离演练。发布过程不合并重名用户，不覆盖现有密码或增加历史余额。

## 参考与差异

从 heiyaoCode/heiyao 的 hy-user 和 hy-account 目录查阅 src/main/java/com/heiyao 下对应的 UserApplication、AccountApplication、UserController、GameAccountInfoController、UserMapper、GameAccountInfoMapper、GameAccountBrightMapper、UserServiceImpl、GameAccountInfoServiceImpl、UserStatus、User、GameAccountInfo、GameAccountBright 与 src/main/resources/bootstrap.yaml。旧库按业务拆分，用户状态 1 正常、2 冻结、3 注销，金额是十进制，商品用 create_user_id 关联卖家，亮点用 account_id 关联商品。沿用[统一身份和商品模型](heiyao-account.md)。原 tools/db-migrate 负责向空目标复制 IM 数据，本次没有调用该工具。

## 工具调用流程

1. [tools/hy-migrate](../../tools/hy-migrate/main.go) 是独立运维命令，无新增 HTTP 或 RPC。script 读取四份已有建表文件并去掉各自事务外层，按固定顺序计算 SHA-256 摘要。run 要求 HY09_POSTGRES_DSN 和 -database 显式匹配，检查 user、friend、friend_request、chat_group、group_member 五表。错误不回显连接字符串。
2. 事务锁保护并发执行。首次迁移若已存在未登记业务表则中止。执行 account.sql、inquiry.sql、promotion.sql、trade.sql，检查关键列。版本和摘要写入 hy_schema_versions。默认回滚并核对原业务表数量，-apply 才提交。同版本重复执行不清表，摘要变更或表缺失会报错。未来改表应单独写增量版本。
3. [配置生成](../../tools/hy-migrate/config.go)只读取原部署目录，检查四个服务的 JWT 设置，保留 MongoDB、Kafka、原有 WS 来源，补充 AccountRpc 与单站来源。兑换密钥首次随机生成，后续复用。正式配置只存在服务器私有目录。
4. [本地演练](../../tests/hy09/rehearse.cjs)在 127.0.0.1:45471 创建独立 PostgreSQL 17 临时集群，建立模拟 IM 数据，验证错误目标、同名表、回滚、提交、重跑与快照恢复。指定导出目录时只解析三个固定表和列顺序的 INSERT 字面量，参数化写入临时表，拒绝其他语法。导入逻辑没有连接线上数据库的选项。
5. 三份导出为 user.sql、game_account_info.sql 和 game_account_bright.sql。按 ID 对账并按亚洲上海时间解释时间字段，价格精确转分，截图按列表、亮点按原顺序存储。临时密码字段置空，冻结卖家商品隔离。仅统计余额和历史收藏数，不创建资金或收藏关系。验证后回滚临时表并关闭、清理本次新建的临时集群。

## 结果与复现

Windows 项目根目录，需有 Go、Node 及 tools/market-local 的 npm 依赖。运行以下命令。

```powershell
New-Item -ItemType Directory -Force bin/hy09 | Out-Null
go test ./tools/hy-migrate
go vet ./tools/hy-migrate
go build -o bin/hy09/hy-migrate.exe ./tools/hy-migrate
node tests/hy09/rehearse.cjs "$HOME/Desktop/hy-开发问题"
node tests/hy09/public.cjs
.\tools\market-local\start.ps1 -Browser
```

本机演练 51 名用户、342 件商品、342 条亮点关联全部匹配。16 个冻结账号关联 131 件商品，剩余 211 件。2 个非零余额及 173 件带收藏数字的商品仅统计。无上述导出时省略目录参数仍可测试结构和恢复。Go 测试和 vet、真实本机 PG 演练、393 次接口检查及三条 Chrome 流程通过。

[线上部署](../deploy/heiyao-hy09.md)使用原 IM 协议和数据，未迁入任何桌面记录。公网验证采用匿名只读请求及 Chrome 390 与 1366 像素窗口，不在生产创建测试订单或冒用真实用户。未验证真实资金支付或真实账号交付。
