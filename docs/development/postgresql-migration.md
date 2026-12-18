# 用户与社交服务迁移 PostgreSQL

日期：2026-12-05。范围是5张关系表及两个RPC；MongoDB消息、Kafka事件协议和Redis缓存一致性机制保留。服务端数据搬迁和发布尚未执行。

## 设计、参考与差异

已读参考 `easy-im-master/go-im/apps/user/rpc/internal/svc/servicecontext.go`、`apps/user/rpc/models/user_model.go`、`apps/social/rpc/internal/svc/servicecontext.go`。参考使用GORM/CacheService，不是本次PG迁移模板。本项目继续沿用现有go-zero逻辑层、svc依赖和sqlx模型，不引入另一套ORM或RPC骨架。

核对本机goctl 1.10.2：`goctl model pg --help`仅列出datasource生成路径，没有直接离线DDL转换。本次保留既有模型文件名和结构，将MySQL骨架改为明确维护的PG CRUD并更新头部说明；未声称执行过PG代码生成，也不得用MySQL生成命令覆盖。未来在线生成应在临时目录对照，保留手写扩展。

## 主要文件和行为

- `pkg/pgstore`：pgx v5.8.0接database/sql，DSN环境覆盖、5秒连接检查、有界池和23505分类。框架仍为go-zero v1.10.3，未降级。
- 两RPC `internal/config`：Mysql替换为Postgres，DataSource可空但必须由相应环境变量补齐；负池大小拒绝。
- 两RPC `internal/svc`：初始化SQLConn，保留读缓存、权限缓存及资料事件；入口关闭拥有的连接池。诊断继续读取同一DB.Stats。
- `usermodel_gen.go`及4个社交CRUD：显式列名、$n参数、用户表双引号，Insert返回int64 ID并用RETURNING扫描，不依赖LastInsertId。
- 手写Model：动态IN/UPDATE/分页参数重新编号，CreatePair用ON CONFLICT (user_id,friend_user_id) DO NOTHING；更新时间用clock_timestamp。群事务仍锁同一群行，不在失败事务中吞错误继续执行。
- 注册、修改用户和好友申请：唯一冲突从MySQL1062改为pgconn.PgError的23505，不改变对外RPC字段。
- 5份SQL：identity主键、TIMESTAMPTZ、SMALLINT状态，保留原唯一/反向索引；不引入原本没有的跨服务外键。
- `tools/db-migrate`：停写窗口辅助复制、保留ID/哈希/时间、目标判空/锁表、行数和序列校准；MySQL仍作为工具依赖，不是业务驱动。
- `internal/pgtest`：仅由测试引用，随机独立schema，结束只清理该schema，不重置现有业务数据。

## 调用链

```text
RPC logic → 原有Model接口 → PostgreSQL参数化SQL → pgx/database/sql
         → 原缓存失效/围栏与资料事件流程 → 原RPC响应
```

用户Insert等内部接口由sql.Result改为int64，故注册、CreateUser、好友申请、建群四处同步使用返回ID。数据库唯一错误不能当成功吞掉；PG事务内错误进入失败状态，原CreatePair的重复关系由ON CONFLICT避免抛错，其他失败通过事务回滚。

## 运行、迁移与验证

服务器地址为用户提供的43.136.35.79:17890，示例凭据是占位符。Compose将BAIYUN_USER_POSTGRES_DSN、BAIYUN_SOCIAL_POSTGRES_DSN传入相应RPC，已有网络保留。完整执行顺序和回退边界见[PostgreSQL部署](../deploy/postgresql.md)。本地ignored YAML追加空DSN Postgres配置并保留原Mysql段供回退，不读取旧MySQL凭据作为PG凭据。

PowerShell本机集成测试（仅对专用测试数据库，拥有CREATE SCHEMA权限）：

```powershell
$env:BAIYUN_TEST_POSTGRES_DSN='host=127.0.0.1 port=TEST_PORT user=TEST_USER password=TEST_PASSWORD dbname=TEST_DB sslmode=disable'
go test ./pkg/pgstore ./apps/user/rpc/... ./apps/social/rpc/... -count=1
```

未设置测试DSN时，真实PG用例明确Skip，不能将其算作数据库实测。sqlmock保留用于精确参数、事务回滚和迁移复制行为测试。

本次已在本机临时PG16.16执行真实用户生命周期、动态更新/查重、保留ID后序列校准、好友申请和双向关系/分页、群创建/邀请/退出/解散/并发容量/失败回滚、社交序列脚本。未连接服务器43.136.35.79，没有真实MySQL源库搬迁、PG服务器上线或新吞吐结果。最终命令结果记录在[当日任务](../tasks/2026-12-05.md)。

## 限制和后续

迁移工具要求源表InnoDB且所有写入停止，不提供CDC、在线双写、跨库原子切换或自动回退。库名、账号、源库额外表、排序规则、TLS和PG备份/持久化需用户核实。新库PostgreSQL的字符串比较与MySQL排序规则可能不同，要验证手机号/昵称业务，不盲目追加citext或新唯一约束。手工数据库写入仍需显式维护更新时间和缓存失效。最高性能和生产容量必须重新压测。


## 2026-12-05 重复注册与数据库熔断修复

服务器模拟账号准备每次先注册再登录，重复手机号触发uk_phone/23505。SQL层将唯一冲突累计为数据库故障，连续14次后user-rpc日志明确breaker is open、后续注册HTTP500。仅业务层把23505转AlreadyExists无法撤回已计入sqlx的失败。

usermodel_gen.go Insert改为ON CONFLICT (phone) DO NOTHING RETURNING id：正常手机号冲突不抛数据库异常，sqlx读取无行返回sql.ErrNoRows（该版本acceptable明确将其作为正常结果），返回到模型后再构造兼容现有pgstore.IsUniqueViolation分类的pgconn.PgError 23505/uk_phone。这里是模型生成的业务兼容错误，不是数据库执行错误；RegisterLogic仍返回AlreadyExists，API仍409，其他约束或数据库连接错误原样返回。没有更新已有用户的密码/昵称，也没有使用“先查再插”替代并发唯一约束。仅针对Insert手机号冲突；Update等其他路径与日志脱敏不在本次修复范围。

参考apps/user/rpc/models/user_model.go、internal/logic/registerlogic.go仅核对分层，本项目沿用当前PG/sqlx实现，不搬参考的旧数据访问。新增postgres_test.go回归：连续100次空RETURNING均映射唯一冲突，随后正常插入成功，真实数据库错误保留。现有用户RPC和pgstore测试通过；真实PG集成因本轮未设置测试DSN跳过，不宣称本次重新连接数据库。

发布仅需替换apps/user/rpc/models/usermodel_gen.go，重建user-rpc；SQL mock测试预期也已更新，新包包括postgres_test.go以免服务器旧测试预期落后。上传不包含运行YAML/.env，不能重新生成goctl模型覆盖本修改。按部署文档执行，再用原账号前缀和密码启动模拟工具检查不再出现重复注册导致的熔断。
