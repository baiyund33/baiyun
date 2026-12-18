# PostgreSQL 接入、数据迁移与发布

> 黑曜已上线。生产操作以 [HY-09 发布与回退](heiyao-hy09.md) 为准，重建 im-ws 需加载组合配置。

2026-12-17 [黑曜交易](market.md)新增 [trade_order 和 trade_notice](../../apps/trade/rpc/models/trade.sql)。商品、优惠券及订单共用事务，im-ws 通过 BAIYUN_IM_TRADE_DSN 在同一库订阅 baiyun_trade。迁移顺序、回退和端口见市场部署。

2026-12-17 新增 [黑曜本地商品服务](market.md)。account-rpc 读取 BAIYUN_ACCOUNT_POSTGRES_DSN，使用 market_account、market_saved 和 [market_inquiry、market_inquiry_message](../../apps/account/rpc/models/inquiry.sql)，先创建商品表再建咨询表。promotion-rpc 通过 BAIYUN_PROMOTION_POSTGRES_DSN 访问 [promotion_coupon 和 promotion_user_coupon](../../apps/promotion/rpc/models/promotion.sql)，使用活动行锁和事务核对库存、个人限额及兑换序号。建表、验证和密钥备份见[市场部署](market.md)。体验库独立，未改动下方 IM 迁移与服务器配置。

日期：2026-12-05。用户提供已有 PostgreSQL 地址 `43.136.35.79:17890`，端口已开放；账号、密码、库名、版本、TLS 和 pg_hba 规则仍需部署者核对。本次没有连接或修改服务器数据库。旧 MySQL 部署文档仅供历史与回退参考，新版两个 RPC 不再使用 Mysql 配置。

## 作用和使用方

user-rpc 保存用户，social-rpc 保存好友、申请、群和成员。IM 的 MongoDB 消息、Redis 协调元数据及 Kafka 主题不在本次数据复制范围。go-zero v1.10.3 分层保留，驱动采用 pgx v5.8.0 的 database/sql 兼容层；MySQL 驱动仅迁移工具及框架间接依赖仍需。

## 配置和连接

- 配置结构：两个 RPC 的 `Postgres.DataSource`、`Postgres.MaxOpenConns`。
- 默认最大连接数64；本地旧社交配置若已有128，新增Postgres块保留该值，服务器必须单独核对连接预算。
- `BAIYUN_USER_POSTGRES_DSN`、`BAIYUN_SOCIAL_POSTGRES_DSN` 分别覆盖两个服务的 DataSource；见 `deploy/postgres.env.example`。
- 两 RPC 的 Compose environment 已传递上述变量，所有既有网络、Redis、资料事件配置保留。
- 当前连接目标明确为服务器IP和开放的17890端口；只有另行确认共享Docker网络和真实服务名称后，才可改为容器服务名及其内部端口，不能把17890误认为内部默认端口。
- 旧本地运行YAML的Mysql块为回退资料，新代码忽略它；新增Postgres块的空DSN要求环境变量提供凭据。服务器可直接以环境变量覆盖旧YAML，但连接池参数须放Postgres块。
- TLS 参数依服务器实际配置。示例的 `sslmode=disable` 不能代替对跨主机TLS的评估；启用证书校验时使用正确主机名、CA及verify-full。

服务器 `/data/baiyun/.env` 填入真实值，不提交仓库：

```dotenv
BAIYUN_USER_POSTGRES_DSN='host=43.136.35.79 port=17890 user=PG_USER password=PG_PASSWORD dbname=USER_DB sslmode=disable TimeZone=Asia/Shanghai'
BAIYUN_SOCIAL_POSTGRES_DSN='host=43.136.35.79 port=17890 user=PG_USER password=PG_PASSWORD dbname=SOCIAL_DB sslmode=disable TimeZone=Asia/Shanghai'
```

不能用MySQL账号密码直接推断PostgreSQL凭据。特殊字符按pgx DSN规则正确转义。可以沿用两个库，也可先评估后放同一新库；必须明确源库分别对应哪个目标，不允许用户ID重编号。

## 前置条件与连接验证

服务器需有Go（运行源码迁移工具时）、psql客户端、Docker Compose及现有依赖。先执行 `psql --version` 确认客户端存在。以下Linux命令中的大写账号和库名都需替换；密码由交互提示输入：

```bash
psql -h 43.136.35.79 -p 17890 -U PG_USER -d USER_DB -W -c 'select version(), current_database();'
psql -h 43.136.35.79 -p 17890 -U PG_USER -d SOCIAL_DB -W -c 'select current_user, current_database();'
```

数据库和最小权限角色由有权限的管理员预先建立，用户应用角色要有目标schema及序列所需权限。不要将测试脚本的trust认证用于服务器。端口开放不等于认证及pg_hba允许。

## 新库建表

先备份原MySQL数据、业务配置及可回退镜像。以下仅适用于全新目标或经核对匹配的表结构；`IF NOT EXISTS`不会修正已有表定义。用户表名称为带双引号的 `"user"`。

在 `/data/baiyun` 执行：

```bash
psql -h 43.136.35.79 -p 17890 -U PG_USER -d USER_DB -W -v ON_ERROR_STOP=1 -f apps/user/rpc/models/user.sql
psql -h 43.136.35.79 -p 17890 -U PG_USER -d SOCIAL_DB -W -v ON_ERROR_STOP=1 -f apps/social/rpc/models/friend.sql
psql -h 43.136.35.79 -p 17890 -U PG_USER -d SOCIAL_DB -W -v ON_ERROR_STOP=1 -f apps/social/rpc/models/friend_request.sql
psql -h 43.136.35.79 -p 17890 -U PG_USER -d SOCIAL_DB -W -v ON_ERROR_STOP=1 -f apps/social/rpc/models/chat_group.sql
psql -h 43.136.35.79 -p 17890 -U PG_USER -d SOCIAL_DB -W -v ON_ERROR_STOP=1 -f apps/social/rpc/models/group_member.sql
```

表使用BIGINT identity、TIMESTAMPTZ和原唯一/反向索引。没有趁迁移新增跨服务外键。updated_at由应用UPDATE显式设置，绕过应用手工UPDATE时需自己维护。

## 历史数据复制

维护窗口内停所有相关写入：关闭入口、压测，等待在途操作结束，停止仍可能修改好友或资料的旧实例及后台任务。确认未决关系事务结束再处理缓存代际，不能因看不见围栏就认定事务结束。两个库迁移期间始终停写，不能只停一边。

`tools/db-migrate`：只读MySQL一致性快照，目标侧排他锁后判空；逐条参数化复制5张白名单表，保留ID/密码哈希/字段值，逐表核对行数并校准序列，目标每次scope在一个事务中提交。源TIMESTAMP通过UTC会话读取，不直接把本地墙钟时间当UTC。工具不负责数据库创建、CDC、在线双写、跨库原子提交或其他额外表；源端表结构、InnoDB和时间数据需先核对。

不要在终端参数中直接写密码。下面通过隐藏输入提供两个完整DSN，输入源DSN时使用真实MySQL主机/端口/库：

```bash
read -rsp '源MySQL完整DSN：' BAIYUN_MIGRATE_MYSQL_DSN
printf '\n'
export BAIYUN_MIGRATE_MYSQL_DSN
read -rsp '目标PostgreSQL完整DSN：' BAIYUN_MIGRATE_POSTGRES_DSN
printf '\n'
export BAIYUN_MIGRATE_POSTGRES_DSN
go run ./tools/db-migrate --scope user --confirm-write
unset BAIYUN_MIGRATE_MYSQL_DSN BAIYUN_MIGRATE_POSTGRES_DSN
```

用户库完成后，重新输入社交源库和目标库DSN，使用：

```bash
go run ./tools/db-migrate --scope social --confirm-write
```

命令前仍需设置两个迁移环境变量。MySQL DSN格式为`USER:PASSWORD@tcp(HOST:PORT)/SOURCE_DB`，PostgreSQL为前述连接格式。迁移后抽查用户密码登录、双向/单向关系、申请状态、群主和成员；行数一致只是基础核对，不替代业务验收。

目标非空时工具拒绝运行，不提供清空参数。提交错误可能是结果未知，先检查目标，禁止自动清空或盲目重跑。序列变化不是普通行事务回滚语义；失败后仍需核对/重校准。若使用其他工具导入，可在停写后使用 `deploy/postgresql/reset-user-sequence.sql` 和 `reset-social-sequences.sql`，脚本仅在其对应库执行。

## 发布和缓存切换

完整上传本次后端文件、pkg、工具、go.mod/go.sum、Compose和SQL；原Model文件名保留，不需要删除旧生成文件。不要覆盖服务器其他组件凭据。

1. 备份运行配置，在.env填写两个DSN，在两个YAML用Postgres设置池大小。
2. 所有旧写入者停止、数据一致且未决事务处理完后，在用户与社交RPC中统一更换 `ReadCache.Prefix`；社交RPC更换 `PermissionCache.Prefix`。例如读缓存`baiyun:read:pg:v1`、权限缓存`baiyun:permission:pg:v1`。其他消费者若共享读缓存也必须使用同一前缀。不要FLUSHDB，不在运行中直接删除dirty。
3. 在 `/data/baiyun` 预检并只重建两个RPC：

```bash
docker compose config --quiet
docker compose up -d --no-deps --build user-rpc social-rpc
docker compose logs --since 2m --tail 80 user-rpc social-rpc
```

此时仍保持外部入口关闭，先专用账号验收再开放。更新后的新进程连接失败会在约5秒启动检查后报出脱敏错误，避免静默退回MySQL。没有变更API/proto，其他服务不因数据库替换必然重建；仍需验证它们到两RPC的连接。

## 验证和日常排错

- 注册/登录（含旧密码哈希）、重复手机号、改名/手机号、批量昵称查询、资料事件失效。
- 好友申请重复/重开、接受/拒绝、单向删除、双向权限、缓存围栏和故障回源。
- 建群/邀请/退出/解散、非成员拒绝、并发邀请容量与失败回滚。
- MongoDB旧历史和会话仍关联原ID，Kafka消息仍完整处理。
- 查看pg_stat_activity/连接预算、超时、慢查询和索引计划，再同参数复测，不能沿用MySQL版本QPS当作PostgreSQL实测。
- connection refused：检查真实监听/映射；pg_hba拒绝：确认业务容器实际源IP；认证失败/库不存在：核对PG凭据和库；relation不存在：核对库/schema/search_path；重复ID：核对序列；旧SQL语法：检查是否只上传部分Model。

日常重启仅用既有 `docker compose restart user-rpc social-rpc`；重启不会完成迁移。应用启动/配置变更后以新进程结果为准。真实PG容器名称与数据目录尚未提供，因此本文不编造服务端容器重启、数据卷或备份命令；先通过管理员核实其现有持久化与备份。

## 回退

保留原MySQL、备份和原镜像。PG未接收新写入前，可在维护窗口恢复旧镜像/YAML/.env及匹配缓存代际。PG已接收新数据后，不能直接切回旧MySQL：先停写、备份并对账/反向同步，防止丢失新增注册和关系。资料事件及Kafka在途消息也要核对，缓存前缀切换不能替代数据恢复。

## 实测状态

服务器发布进展：独立计数与导入一致，PG max_connections100。用户已构建并启动新user-rpc/social-rpc，日志到达RPC Starting输出，权限缓存和资料事件消费者启用。其他API/IM/WS恢复及业务验收仍待执行；新性能尚未测。

2026-12-05用户服务器更新：容器名`postgres`，PG17.0，目标bydatabase/public，原MySQL五表都在im。停服并备份后工具实际迁移成功：user6646、friend804、friend_request403、chat_group1、group_member6，行数核对及序列校准通过，两scope均提交。工具运行在宿主机时，源必须使用已确认的127.0.0.1:50150，而不是业务容器专用mysql:3306。此修正只用于迁移进程，不改旧配置。尚需PG独立计数、缓存切换、RPC构建启动及业务验收，不要重复导入。容器内可用`docker exec -it postgres psql -U postgres -d bydatabase -W`，不要求宿主机安装psql；PG持久化/备份配置仍待核对。

本地隔离PostgreSQL 16.16（Zonky测试二进制，回环临时端口）已用于真实SQL/事务/唯一冲突/并发群容量/序列脚本验证，测试结束关闭。全仓Go测试曾通过；最终适用检查见当日任务。迁移工具复制参数及ID/时间/行数/序列行为有sqlmock测试，服务器5表复制已由上述用户输出确认。服务器构建发布、业务验收与新性能仍待执行。


## 2026-12-05 已迁移后的运行配置补齐

用户确认五表迁移计数及7业务容器启动后，发现服务器user.yaml仍有旧Mysql块、无Postgres块。新版PG DSN由.env传入，因此启动成功不代表YAML池大小与缓存代际已更新。请使用[配置更新包说明](../../deploy/postgresql/config-update/README.md)，将本机bin/baiyun-postgres-config-20261205.zip经FinalShell上传/tmp。包仅改两RPC YAML、预检.env/Compose，不重复导入或修改其他服务。两个RPC各32连接适配当前max_connections=100预算（仍需为其他连接留余量），两端共享读缓存前缀baiyun:read:pg:v1，权限缓存前缀baiyun:permission:pg:v1。

只需短暂停止两个RPC、备份应用配置，再force-recreate加载挂载文件和环境变量，无需build。Redis/Etcd/资料事件等既有值保留。详细命令和恢复边界见包README。2026-12-05本机6项更新器测试和两实际YAML变换解析通过；服务器应用及端到端业务验收待用户执行，新PG性能未测。


## 重复注册修复发布（2026-12-05）

修复包bin/baiyun-user-register-fix-20261205.zip仅包含用户模型实现和配套SQL mock测试，解压到/data/baiyun相同路径。手动单文件上传也可：先备份apps/user/rpc/models/usermodel_gen.go，再替换该文件，执行docker compose up -d --no-deps --build user-rpc，然后查看日志。替换前后保持现有.env/YAML和PG数据；不改表、重迁移或重启MySQL。源码改动必须build，只有restart不生效。

服务器新发布和模拟注册恢复仍待用户验证；本机go test ./apps/user/rpc/... ./pkg/pgstore/...通过，连续重复冲突不熔断回归通过。当前后台脚本失败会退出，修复后需再次/data/sh/simulate-chat.sh start，使用原统一密码。测试日志脱敏另行处理。
