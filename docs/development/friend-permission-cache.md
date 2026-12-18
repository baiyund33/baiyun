# 好友权限缓存：版本、写围栏与故障回源

## 状态和目标

2026-10-22已实现并本地验证，默认关闭；服务器部署、真实Redis故障/崩溃及性能对照待用户执行。用于减少CheckChatPermission重复查询MySQL，仍要求双方关系都存在才允许聊天，不绕过权限检查。

此前同参数500账号/3000条每秒30秒：关闭SQL成功日志后77165条完整写入/受理/保存/实收，未达90000；权限RPC均120.70ms、SQL调用均48.78ms，仍有连接等待。线上im.friend已确认(user_id,friend_user_id)联合唯一索引和常量表计划。本次保持池128、Mongo100条/10ms及其他参数，单独对照权限缓存，不承诺3000或6000达标。

## 参考及差异

已阅读参考项目：

- `apps/social/rpc/internal/svc/cacheservice.go`：参考在ServiceContext初始化Redis依赖；参考Get/Set使用Background，本项目每次Redis操作有截止时间。
- `apps/social/rpc/internal/logic/friendputinhandlelogic.go`：沿用同意申请事务内建立双方关系、提交后返回；本项目在变更前建立写入围栏，不能只在提交后尽力删除缓存。
- `apps/social/rpc/internal/logic/friendlistlogic.go`：对照列表与授权的不同职责。参考目录没有本项目同名deletefriendlogic.go，不声称复用了该方法。

没有直接复用pkg/readcache：列表失效失败可以等待TTL，授权缓存若继续使用旧允许值则可能在删除好友后错误放行。新缓存放在social-rpc的internal包，仅供本服务，不另建微服务、不修改协议或生成文件，也不改已有列表缓存。

## 文件与调用流程

| 文件（相对仓库根目录） | 职责 |
| --- | --- |
| apps/social/rpc/internal/permissioncache/cache.go | Redis缓存、版本、围栏、singleflight、降级和统计 |
| apps/social/rpc/internal/config/config.go | 独立PermissionCache配置 |
| apps/social/rpc/internal/svc/servicecontext.go | 初始化并共享权限缓存 |
| apps/social/rpc/internal/logic/checkchatpermissionlogic.go | 缓存检查，真正回源时记录friend_sql_mutual |
| apps/social/rpc/internal/logic/deletefriendlogic.go | 单方删除前建立围栏，成功后换版本 |
| apps/social/rpc/internal/logic/handlefriendapplicationlogic.go | 同意申请前围栏，确认事务提交后换版本；拒绝不动关系缓存 |
| apps/social/rpc/social.go | 关闭依赖、启动状态和5秒统计 |

生产源码为上表七个文件，须一起上传，尤其新增目录不能漏。测试为permissioncache/cache_test.go、logic/permissioncache_test.go和config/config_test.go；示例配置为etc/social.example.yaml，测试和示例可选同步，不用示例覆盖服务器正式YAML。

读流程：WS权限RPC → CheckChatPermission → PermissionCache.Check → Redis版本/围栏快照 → 命中返回；未命中singleflight合并 → 原AreMutualFriends查询 → 版本和围栏仍匹配才写缓存 → 返回。

写流程：参数/申请身份校验 → BeginChange（先更换版本并加入唯一写围栏）→ 原数据库删除或好友事务 → 明确成功后Complete（再换版本，仅移除本次围栏）→ 列表缓存原有失效 → 原响应。

## 配置和启动行为

服务器保留`apps/social/rpc/etc/social.yaml`所有既有DataSource/地址/凭据及Mysql.MaxOpenConns=128，根层新增：

```yaml
PermissionCache:
  Enabled: true
  Host: redis:6379
  Prefix: baiyun:permission:v1
  TTLSeconds: 30
  TimeoutMs: 50
  FillTimeoutMs: 2000
```

Enabled默认false，与ReadCache.Enabled及BAIYUN_READ_CACHE_ENABLED完全独立。参数缺省为上面数值，TTL允许1～300秒，Redis操作超时5～1000ms，独立回源超时100～5000ms。认证可由Pass字段或现有非空BAIYUN_REDIS_PASSWORD提供，非空环境密码优先；Compose中空密码环境值不会覆盖配置Pass，不输出密码/令牌/原始查询错误。

New不强制Ping，Redis暂不可用时服务仍可启动并回查MySQL。首次使用必须能执行CONFIG GET maxmemory-policy并确认为noeviction，再允许使用授权缓存和建立围栏；否则读回源，关系写入返回可重试Unavailable，防止围栏被淘汰。策略通过后在该进程内复用核对结果，运行期间不得切换淘汰策略。详见[Redis部署约束](../deploy/redis.md)。

版本键保留约2倍TTL加回源上限与余量，缺失后随机新版本，旧版本不复用；数据TTL30秒。正、负结果都可缓存，SQL错误/超时/取消不缓存。每个进程有随机数据代际，关闭缓存期间改过数据库、再次开启时不会复用旧进程的数据。

## 键与一致性边界

例如账号16、17，两个方向使用同一个好友对：

```text
baiyun:permission:v1:pair:16:17:version
baiyun:permission:v1:pair:16:17:dirty
baiyun:permission:v1:pair:16:17:data:<进程代际>:<关系版本>
```

data仅为字符串1（双方允许）或0（不允许），其他内容视为损坏，回查并修复；不存聊天内容、JWT或密码。dirty为变更token集合，不设自动过期。允许同一好友对有多个并发变更，一次Complete只删除自己的token，不能清掉其他变更的围栏。

- Lua原子核对版本且dirty为空才回填，防止删除前已开始的SQL把旧允许结果重新写入；被拒绝的旧回源结果会再查一次当前数据库，不回填。
- 任一方向删除都使这对好友的双向权限失效；同意申请使之前的负缓存失效；拒绝申请不改变关系缓存。
- 同一进程、同一好友对和版本使用singleflight，不是跨实例分布式锁。每个实例数据代际不同，缓存冷启动各自查库；共享关系版本/围栏用于跨实例失效。
- 一个等待者取消不取消共享回源；回源有独立上限，服务关闭时取消剩余回源。健康情况下不另起常驻缓存采样goroutine。

**故障语义：**

1. Redis读取/写缓存失败：有界失败，读权限回查MySQL；短时退避避免每条请求反复等缓存超时，不把错误当作允许。
2. 变更前无法建立围栏：不执行数据库关系写入，返回Unavailable，用户可重试。这是启用授权缓存后的明确可用性取舍，不同于列表缓存的尽力失效。
3. 数据库操作成功后Complete失败：业务仍返回已确认的成功，保留围栏，该好友对持续查库，不能靠TTL自动恢复旧授权。
4. 数据库错误/提交结果未知：保守保留围栏，原业务返回原错误；已知回滚也保守按此处理，牺牲该好友对缓存命中而不冒险授权。
5. 应用崩溃遗留围栏：新进程也会看到dirty并查库；重启应用不会自动清理。只有管理员确认该好友对所有未决事务都已结束后，才能原子换新版本并清理该对dirty元数据；不删除数据库、不FLUSHDB，不把清理作为默认排错命令。

这是数据库与Redis协调的应用协议，不是跨库原子事务，也不承诺重叠请求的严格线性撤权：已经在变更前开始的检查仍可能返回当时数据库快照。正常变更已确认完成后，新检查不能使用旧版本缓存。

部署前提：单节点Redis、noeviction、同一Redis和Prefix、所有执行关系写入的实例都使用本协议。不能混用仍启用缓存的实例和绕过围栏写关系的旧实例/禁用实例，也不能绕过应用直接改friend表后期望立即失效。Redis恢复旧快照/丢失围栏不在无损故障保证范围；恢复时先关闭所有权限缓存、暂停关系写入，确认未决数据库操作结束后更换Prefix再开启。不得在运行中清空/回滚协调元数据。多实例滚动开关、Redis数据丢失恢复需专门运维流程，不能以本地测试代替验收。

## 统计

保留BAIYUN_CHAT_DIAGNOSTICS=true，每5秒：

- friend_sql_mutual：只计实际SQL回源；正常命中时不增加，不能再要求与消息数相等。
- permission_check：social内完整权限检查耗时，含缓存/回源；WS的permission_rpc仍计每条RPC。
- chat_permission_cache_stats：本窗口hits（首次查找直接命中）、misses（首次未命中，含合并等待者）、dbLoads、fallbacks、cacheErrors、dirtyLookups、staleFills、sharedResults、mutations、fenceRejected、uncertainWrites。

sharedResults包含参与共享结果的首个调用者，不等于精确节省SQL次数；fallbacks可包含回源内部再次降级，不要用所有分类简单相加当请求数。命中、回源、正常权限和错误要一起看，不能只凭startup enabled=true认定缓存健康。围栏首次策略核对需要Redis CONFIG GET权限，失败时cacheErrors和fallbacks会增加。

## 本地验证

已执行gofmt；以下回归通过：

```powershell
go test ./apps/social/... ./apps/im/ws/... ./pkg/readcache/... ./pkg/chatdiag/... -count=1
go test ./apps/social/rpc/internal/permissioncache ./apps/social/rpc/internal/logic -run TestPermissionCache -count=5
go vet ./apps/social/... ./apps/im/ws/... ./pkg/readcache/... ./pkg/chatdiag/...
```

最后完整回归：permissioncache4.742s、social logic9.462s、config10.100s、social models6.758s、WS logic7.375s、MQ8.517s；新增测试重复5轮通过（cache6.385s/logic5.439s），vet通过。Linux amd64 CGO0 social-rpc构建通过，临时产物baiyun-permission-cache-75156090860a4960a443c7fdc0c0d62c。未race（当前CGO0），未运行真实Redis/MySQL/Kafka故障注入或服务器发压。

核心11个测试函数及业务6个测试函数、配置1个测试函数覆盖：双向同键、负缓存/TTL/损坏、代际切换、错误不缓存/回源panic、Redis故障/黑洞超时、认证、noeviction保护、两阶段失效、并发旧回填、singleflight与取消等待者、多个围栏、失败/未知结果保留、跨客户端失效失败降级、单方删除、同意/拒绝、提交未知/回滚、故障前置围栏不写库、默认关闭/独立开关。策略探测在miniredis中模拟CONFIG响应，不能冒充真实Redis策略或ACL验收。

## 上传与部署

1. 上传上表七个生产Go文件，保留整个新增permissioncache目录中的cache.go；不只上传入口或逻辑文件，避免缺包/字段编译错误。
2. 在服务器正式social.yaml根层合并上方PermissionCache配置；保留Mysql.MaxOpenConns128和原凭据，不上传本地YAML覆盖。
3. 按已有认证方式核对Redis策略。无认证时可执行：

```bash
docker exec redis redis-cli CONFIG GET maxmemory-policy
```

必须为noeviction。若返回NOAUTH，使用现有认证流程，不将密码贴入聊天/源码。若策略不同，先保持Enabled=false，评估共享Redis用途后再由操作者决定策略调整，并持久化到现有redis.conf；代码不自动修改Redis全局设置。首次启用还需Redis用户有CONFIG GET、EVAL及相关GET/SET/SCARD/SADD/SREM权限。

Ubuntu在/data/baiyun，仅重建social-rpc：

```bash
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build social-rpc
docker logs --since 2m social-rpc 2>&1 | grep 'Friend permission cache'
docker exec social-rpc printenv BAIYUN_CHAT_DIAGNOSTICS
```

预期Friend permission cache: enabled=true和诊断true。无业务时hits/loads为0正常；启动行只确认配置，不保证Redis已可用。开启后用两个专用测试账号验证能发送→单向删除→双向均拒绝→重新申请同意→恢复，避免操作真实用户关系；这组服务器业务验收尚未执行。

## 同参数压测与回退

### 6000档缓存降级实测（2026-10-22）

已读取7da9b4三报告和6000双日志。500账号6000条/秒30秒，180000计划仅87313条实际写入，实际2910.363/s、busy92687；已发全部受理/保存/实收并通过本轮范围审计，消息错/未知0，排空0.201秒。受理P99 361.867ms、保存497.572ms，高于3000档。cacheErrors1691、fallbacks66908、hits19932（约22.83%）、SQL67158；所有活动窗口有错误，并非仅首次冷启动。权限RPC均126.218ms、social check47.082ms，SQL均55.624ms、池等待35438次/1263815.143ms。降级保证了当前消息查询权限不被绕过，但造成大量回SQL压力。

该轮部署版本的failure只保留累计错误数，错误设置进程全局2秒退避，窗口日志不能区分pool wait、dial、read/write、context deadline或Redis返回错误。不能仅凭Redis CPU均3.07%断言其健康，也不直接认定50ms超时为根因。Mongo批均11.586ms、checkout0.0103ms、队列dispatch0.0151ms且错0，尚不足以将此轮解释为Kafka或Mongo容量极限。2026-10-23已实现[恢复治理与分类诊断](friend-permission-cache-recovery.md)，修改退避和池策略并提供验收脚本；新版本服务器未复测，6000目标尚未达标。

### 2026-10-22 首次服务器对照

后续同参数复测server-burst-20261022T142229Z-3f125a及repeat-20261022T142224Z双诊断已核对：90000条全部写入、受理、保存确认、接收与历史匹配，实际2999.996/s，busy/调度/全局在途丢弃0，保存P99 100.762ms、受理67.792ms、排空0.051秒。缓存hits89511（99.46%）、SQL250次、miss489（并发合并），缓存错误/降级及SQL池等待均0；permission RPC均9.108ms、social check1.885ms。前轮启动期88次错误未复现，不能反推其错误类型已查明或故障已修复。相对无缓存2572.112/s，实际写速提升16.64%，保存P99降低76.61%，仅同场景单轮对照。

本轮status仍failed：250个历史会话均达到100页上限，源码hasFailures明确将Audit.Truncated计失败。当前全部ID找到不代表全量历史重复审计完成，不能删除此条件或称报告完整passed。后续应改为本轮ID范围有界核验再重跑，未授权前不代改工具。MySQL burst CPU均0.48%、WS100.30%（100%=一核）、social75.50%、Redis14.24%；发压均57.81%峰65.30%、快照峰0.112ms。3000条/秒30秒发送目标达到，不扩展为极限/长期容量或好友变更/故障验收。

实际读取server-burst-20261022T141411Z-1abff5三报告及baiyun-social/ws-permission-20261022T141405Z.log。用户已提供认证后的noeviction、启动enabled=true和诊断true结果。相同500账号、3000条/秒30秒、accepted/2000，最终87928条写入、受理、保存确认、实收与历史匹配相等；实际写速2930.859/s，比关闭缓存时2572.112/s提高13.95%。90000计划仍少2072条，均为工具busy未发；无调度/全局在途限制丢弃，消息错误/未知0，不能将failed理解为已发消息丢失。保存P99由430.721降到386.628ms，排空0.0504秒。250会话历史扫描全部截断，不能扩展成完整重复审计。

权限RPC均120.698→22.725ms（降低81.17%），social完整permission_check均7.092ms；SQL仅10239次，比87928逐条查询少88.36%，hits77499、misses479、sharedResults380。cacheErrors88和fallbacks9984集中在首两活动窗口：22:14:30窗口88错误、6512降级，35窗口另3472降级；之后SQL和错误全0，完整权限检查均约1.26～1.96ms。汇总不保留错误类型，不能直接认定是50ms超时、认证或连接池问题，也不能声称缓存全程无故障。dirty/stale/mutations/fenceRejected/uncertainWrites均0只说明本轮没观测到，不代替关系变更验收。

池等待3150次、累计82762.427ms。burst资源7样本CPU均MySQL5.32%（前91.24%）、Redis13.39%、WS94.44%、social73.81%、Mongo13.02%、Kafka26.03%；Docker100%为一核。发压30样本均55.31%峰63.71%，快照峰0.202ms。数据支持数据库重复权限查询压力下降，不足以定位剩余WS/RPC唯一瓶颈。下一步保持进程/配置同参数复测观察错误是否再现；若再现补脱敏分类后定位，不直接提高超时或称3000稳定容量已达标。服务器好友变更失效/并发和故障验收仍待执行。

保持500账号/3000条每秒30秒、accepted、在途2000、Mongo100条10ms、池128及SQL成功日志关闭：

```bash
cd /data/baiyun
started=$(date -Iseconds)
tag=$(date -u +%Y%m%dT%H%M%SZ)
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker logs --since "$started" im-ws 2>&1 \
  | grep 'chat_diag_latency' > "/tmp/baiyun-ws-permission-$tag.log"
docker logs --since "$started" social-rpc 2>&1 \
  | grep -E 'chat_diag_latency|chat_diag_pool|chat_permission_cache_stats' \
  > "/tmp/baiyun-social-permission-$tag.log"
wc -lc "/tmp/baiyun-ws-permission-$tag.log" "/tmp/baiyun-social-permission-$tag.log"
```

提供三报告及两日志。重点看SQL回源次数显著少于消息数、hits增加、cacheErrors/fenceRejected/uncertainWrites为0、permission_rpc/permission_check、busy/未发、最终保存/实收/历史和资源。错误不能计作缓存收益，不声称热缓存重复好友对等同随机冷账号容量。既有100页历史审计截断仍待处理，不因为消息均找到就宣称完整重复审计。

回退：当前单social-rpc实例将PermissionCache.Enabled=false，诊断true强制重新创建该服务加载配置，保留新源码/SQL路径和既有数据。多实例必须统一停止使用缓存，不能混合开启与绕过围栏的写入者。不要删除Redis数据库或手动清理dirty恢复命中率；重新开启使用新进程数据代际，但保留未决关系围栏，未决事务需按前述运维边界确认处理。
