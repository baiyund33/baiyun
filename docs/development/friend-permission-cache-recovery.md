# 好友权限缓存降级治理与恢复验收

更新：2026-10-23。任务 P10-122，承接 2026-10-22 的 6000 档降级排查。代码和隔离测试完成；服务器2500/s60秒全量验收、200/s负载下Redis暂停2秒及自动恢复验收已通过。6000档目标仍未达，十分钟观察按用户要求延期，不扩大为长期生产容量或Redis数据丢失恢复。

## 原因与本次范围

旧版 6000 条/秒、30 秒出现 cacheErrors=1691、fallbacks=66908，MySQL 回源和池等待增加。旧日志没有 Redis 错误类型，不能确定首个故障是网络、池等待还是服务端错误。本次修复已确认的两个放大因素：单次错误触发进程级 2 秒退避，以及退避到期同时恢复请求；同时补足分类证据，便于新一轮判断真正原因。

不改好友权限语义、SQL、Mongo 批次、Kafka 分区、消息受理/保存协议或 MySQL 池。不把最终保存齐全但目标未达的报告改判通过。

参考：`go-im/apps/social/rpc/internal/svc/cacheservice.go` 使用 Redis 客户端缓存数据。本项目仍由 go-zero ServiceContext 初始化；双向授权、写围栏、错误分类和恢复探测为本项目需求，参考的简单 GET/SET 无这些保证，未照搬其无界后台上下文。

## 修改文件和运行流程

| 文件 | 职责 |
| --- | --- |
| `apps/social/rpc/internal/permissioncache/cache.go` | 有界 Redis 池与超时配置，接入恢复闸门、操作分段和既有围栏 |
| `apps/social/rpc/internal/permissioncache/resilience.go` | 错误脱敏分类、连续失败短路、单请求恢复探测、连接池汇总、预热 |
| `apps/social/rpc/social.go` | 服务开始接收请求前有界预热；失败可启动，读取回 SQL |
| `apps/social/rpc/etc/social.example.yaml` | 新字段示例，默认关闭权限缓存；不要覆盖正式 YAML |
| `tools/ws-loadtest/permission_verify.py` | 复用原发压器，生成独立配置、自动收集诊断并做验收判定 |
| `tools/ws-loadtest/test_permission_verify.py` | 模拟运行与故障触发、判定和敏感信息处理测试 |

`CheckChatPermissionLogic` → `Cache.Check` → 健康时 Redis lookup → 命中返回；未命中沿用同一好友对/版本 singleflight 合并 SQL 回源，再以 Lua 校验版本和 dirty 后回填。错误或退避时仍查真实 SQL，不将错误缓存成允许/拒绝结果。

恢复闸门：一秒内依赖错误达到阈值才短路（直接跳过缓存），默认退避 500ms。池排队超时、池耗尽、本地关闭和请求取消不触发全局短路，仍记录错误。认证、权限、OOM 和不安全淘汰策略立即短路。退避结束只允许一个 lookup 探测，其余读继续回 SQL；成功才恢复。较早成功探测不能覆盖探测期间新的短路故障。该策略不提供 SQL 侧限流或无限承载能力。

`BeginChange` 仍必须在修改数据库前建立围栏，Redis 不可用时拒绝无围栏的关系写入；确认提交后 `Complete` 失效，失败保留 dirty。不会为了恢复命中率清 dirty、清库或跳过权限检查。Redis 重启、回滚或元数据丢失仍须按原文档运维隔离，短暂网络恢复测试不覆盖这些情形。

## 配置与诊断

正式 `PermissionCache` 原字段保持，新增字段可不填，旧 YAML 自动获得默认值：

```yaml
DialTimeoutMs: 500
PoolSize: 64
MinIdleConns: 8
FailureThreshold: 8
RecoveryBackoffMs: 500
```

`DialTimeoutMs` 分离建连/预热预算；热查询、读写和取池连接仍受原 `TimeoutMs: 50` 有界约束，热请求不会因为该字段允许无限等待。启动预热总上下文 2 秒。连接总量硬上限 64、预留空闲 8、最多 8 个并发建连；关闭命令重试，单次建连尝试，不掩盖超时。MinIdleConns=0 按当前默认处理为 8；需要调整时使用 1～PoolSize。默认值不是已验证的最优容量。

已有每 5 秒 `chat_permission_cache_stats` 保留。新增 `chat_permission_cache_diagnostics`，包含：

- `errorCounts`：`操作:分类`，例如 `lookup:pool_timeout`、`lookup:context_deadline`、`policy:noauth`。分类为固定文本，不输出驱动原文、地址、密码、命令或用户对。
- `operations`：policy、lookup、fill、fence_begin、fence_complete 的 calls/errors/totalMs/maxMs。不是 P95/P99；已有业务分段分位继续由 chatdiag 提供。
- `poolTimeoutsDelta`、`poolWaitCountDelta`、`poolWaitDurationDeltaMs`、`poolStaleConnsDelta`，以及当前 totalConns/idleConns/pendingRequests。
- `circuitOpenDelta`、`recoveryDelta`、circuitOpen 和 probeInFlight。

启用已有 `BAIYUN_CHAT_DIAGNOSTICS=true` 才定期输出，不逐条记录 SQL/Redis 成功日志。字段中的累计耗时允许超过窗口墙钟时长，因为多个请求并发等待。指标使用现有 go-redis v9.21.0 API。

## 上传与部署

本次必须上传三个生产 Go 文件：cache.go、**新增 resilience.go**、social.go，以及新增 permission_verify.py。测试、示例和此文档可一起上传。不需要重建 im-ws、Kafka、Redis 或 MySQL。前提是服务器已经有此前范围审计版 tools/ws-loadtest 和权限缓存业务接入；若服务器缺此前实现，应先完整同步对应源码，不能只补入口。

在服务器 Ubuntu `/data/baiyun`，确保没有正在运行的压测：

```bash
cd /data/baiyun
go test ./apps/social/rpc/...
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build social-rpc
docker exec social-rpc printenv BAIYUN_CHAT_DIAGNOSTICS
docker logs --since 2m social-rpc 2>&1 | grep 'Friend permission cache'
```

保留服务器正式 social.yaml 的 `PermissionCache.Enabled: true`、noeviction、认证及 Mysql.MaxOpenConns=128，不覆盖凭据/网络。空闲指标为零正常；验证脚本会要求出现新诊断和真实命中，不能仅凭 enabled=true 判断健康。主机无 Go 时可依赖现有 Docker 构建，但发压器仍需服务器原有 Go 工具链。

## 逐项真实验收

脚本使用服务器已有 `tools/ws-loadtest/burst.kafka.3000.local.json` 作为基底，要求 500 账号、accepted、maxInFlight=2000，保留消息大小、连接地址和其他字段。所有配置独立存放，不覆盖基底；密码交互输入，不写配置/报告。各项依次运行，不叠加。

| 模式 | 发送负载 | 用途 |
| --- | --- | --- |
| compare | 6000/s × 30s，180000 条 | 与上一轮高档保持参数一致，定位降级是否复现 |
| steady | 3000/s × 60s，180000 条 | 既有速率延长发送时间，跨 30 秒 TTL |
| soak | 300/s × 600s，180000 条 | 十分钟、约 20 个 TTL 周期，关注长期恢复/资源趋势 |
| recovery | 200/s，20+20+30 秒，14000 条 | 中间阶段暂停共享 Redis 全部命令 2000ms，观察回源与自动恢复 |

每轮不超过当前 300000 条、单阶段 600 秒、总发送 1200 秒的限制（2026-10-23用户授权由初版20万扩展为30万，见[100秒测试](message-loadtest-3000x100.md)）。soak 是低速持续验证，**不是 3000/s 持续十分钟验收**；继续采集工具开销，超限仍拒绝。

先做同参数 compare，查看结果后再执行后续：

```bash
python3 tools/ws-loadtest/permission_verify.py --config tools/ws-loadtest/burst.kafka.3000.local.json --mode compare --dry-run
python3 tools/ws-loadtest/permission_verify.py --config tools/ws-loadtest/burst.kafka.3000.local.json --mode compare --confirm-write
```

然后在无其他任务时分别执行：

```bash
python3 tools/ws-loadtest/permission_verify.py --config tools/ws-loadtest/burst.kafka.3000.local.json --mode steady --confirm-write
python3 tools/ws-loadtest/permission_verify.py --config tools/ws-loadtest/burst.kafka.3000.local.json --mode soak --confirm-write
```

故障项在专用测试时段执行。**它会暂停同一 Redis 上所有业务命令 2 秒**，需要账号有 CLIENT PAUSE 权限，Redis ≥6.2；沿用本项目 Redis 6.2.12。脚本只连接服务器本机 127.0.0.1:3333，若现有映射不同用 `--redis-port` 指定，ACL 用户可加 `--redis-user`。先输入 Redis 密码，再输入压测账号统一密码，两者不同。显式参数表示操作者确认共享实例影响：

```bash
python3 tools/ws-loadtest/permission_verify.py --config tools/ws-loadtest/burst.kafka.3000.local.json --mode recovery --confirm-write --confirm-shared-redis-pause
```

CLIENT PAUSE 在服务端自动到期，脚本退出也不需手动解冻；不执行容器 pause、重启、清库或 CONFIG SET。鉴权/命令失败不算故障验收成功；未观察到故障期回源、成功恢复和恢复后健康命中也不算成功。该项验证短暂不可用，不模拟 Redis 丢数据，也不代替 Kafka/WS 崩溃重放测试。

## 报告与判定

输出两个目录：原引擎 `server-burst-*` 保留 report.json/resources.jsonl/generator.jsonl；新 `permission-模式-*` 保存本轮 config.json、ws.log、social.log、verification.json，后者记录原报告目录。请一起保存，不要只保留终端最后计数。

所有模式要求引擎原 status=passed（计划达到、保存/实收齐、本轮范围历史核验通过及原错误检查），出现缓存统计/新诊断/命中，且关系围栏异常和未知写入为零。正常模式额外要求 cacheErrors=fallbacks=0；故障模式允许故障窗口回源，但必须 recoveryDelta>0，且故障结束十秒后有命中窗口、错误与回源恢复为零。采集或命令失败保留 failed，不降低阈值强行通过。

脚本未预设业务延迟 SLO（业务允许的延迟目标），passed 不等于生产认证。还须比较 P95/P99、busy/调度丢弃、SQL 池等待、CPU/内存/GC 趋势和 Kafka 最终 Lag。若 compare 仍失败，先按 errorCounts 和池指标区分 Redis/调度/权限回源原因，不盲目扩池、调在途或认定 Kafka 极限。

## 本地验证与边界

2026-10-23：适用 Go 回归、vet、Linux social-rpc 构建通过；Python 16 项测试通过。恢复测试覆盖单次错误不全局短路、500 并发只放行一个探测、失败再退避、较早成功不能覆盖新故障、四次 TTL 过期重新回源、故障读不复用旧允许、无围栏拒绝变更、确认变更后负缓存恢复，以及脱敏分类/旧配置默认值；原失效/并发回填/故障测试继续保留。

本地使用 miniredis 和模拟进程/套接字，不等于实际 Redis CLIENT PAUSE、Kafka/Mongo 持久化、服务器持续容量或故障恢复已经通过。当前环境无 Docker/服务器会话，真实测试明确待操作者执行。回退沿用独立 PermissionCache.Enabled=false 后重建 social-rpc；所有关系写入方必须统一遵循旧文档边界，不能清围栏提命中率。

## 服务器首次compare结果（2026-10-23）

已读b62a3e三报告。6000/s30秒、180000计划，107300全受理/保存/实收/本轮历史匹配，实际3576.665/s；busy72700未发，调度/全局在途丢弃0，原报告failed保留。相对上一高档87313条增加22.89%，尚未达到6000目标。已发消息错误/超时/未知/重复/逆序0；250会话范围审计完整无截断、缺失。受理P99 363.063ms、保存468.350ms，排空0.152149秒。

burst资源7样本WS CPU均99.94%、social78.20%、MySQL33.82%、Redis11.67%、Mongo9.72%、Kafka21.20%；发压30样本CPU均62.54%峰78.99%、快照峰0.391ms。100%代表一核，不能仅凭此确定唯一瓶颈。尚缺验收目录permission-compare-20261022T231631592600Z中的social.log/ws.log/verification.json，无法确认cacheErrors/fallbacks是否消失或新诊断生效。下一步先读现有日志，无需立即重跑或改参数；持续运行及故障恢复尚未执行。

### 补充诊断：降级减少但未解决

随后已读同轮四验收文件。诊断和日志采集成功，验证失败还包括缓存错误/降级未归零。cacheErrors794（较旧1691少53.05%）、fallbacks16282（较66908少75.67%）、hits90522、dbLoads16532。lookup错误为context_deadline360、pool_timeout138、write_timeout173、read_timeout61、network_timeout62，无认证/ACL/OOM/dial错误。Redis池等待23410次、累计310451.049ms，stale连接296，短路与恢复各13；最后窗口20382命中无错误/降级，说明能恢复但仍多次重入故障。

SQL平均58.605ms，MySQL池等待7596次/287293.379ms；social权限逻辑17.144ms，WS权限RPC87.246ms，差额含RPC排队、调度等，不能直接断言网络慢。Mongo1521批均13.839ms、checkout0.026ms、dispatch0.035ms均无错。kafka_fetch极大等待包含此前空闲，不当作逐消息处理时间。

下一项只调整服务器`PermissionCache.TimeoutMs: 200`（原50），保持池64和其他字段/负载不变。该字段同时影响此Redis客户端热读/写/取池预算，仍有界；并非修改压测timeoutMs10000，不增加重试。挂载YAML变更后仅`docker compose restart social-rpc`，无需重建镜像/WS/Kafka。保持诊断true、6000/s30秒原compare命令，再对比错误/回源/连接流失、完整性和尾延迟。此为有证据的单项对照，未证明50ms是唯一原因，也未执行该参数实验；持续运行、Redis故障和生产SLO仍待验证。

### 200ms预算单项对照结果

后续3db99f三报告和232300354125Z验收四文件已读。6000×30计划180000，实际121298写/受理/保存/实收/范围匹配、4043.227/s，较前轮3576.665/s增加13.05%。busy58624、全局在途限制78、调度丢弃0，未发58702，故原status仍failed，不计6000目标通过。审计250会话完整、2505页、121548扫描含250旧边界，缺失/截断/重复/消息错误/未知均0。

缓存健康检查本轮通过：hits120795、SQL257，cacheErrors/fallbacks/围栏异常/未知写入/连接流失/池超时/短路均0。Redis池仍等待29841次/438573.410ms，MySQL池等待归零；不能把超时消失描述为没有排队。受理P99 232.158ms、保存465.257ms、排空0.151057s；social业务均9.228ms，WS权限RPC72.852ms，差额仍可能含调度/排队等。Mongo批13.061ms、checkout0.013ms、dispatch0.043ms且0错。WS CPU均109.64%、social81.64%、MySQL0.49%、Redis16.45%、Mongo12.80%、Kafka18.80%（一核口径），发压CPU均67.66%峰81.68%，无调度丢弃。单轮数据支持当前场景降级未复现，不等于长期稳定/故障恢复。

下一步保持服务器200ms/池64，按前文steady→soak→recovery依次执行；每项失败先分析，不扩大池/在途或盲提6000。无需重新构建服务。steady验证3000/s60秒，soak为300/s十分钟而非3000/s十分钟；recovery需专用测试时段显式确认共享Redis命令暂停2秒。三项结果尚待提供。

### 3000/s一分钟持续结果

319aad三报告和232759132587Z四验收文件已读。180000计划179799实际写入并全部受理/保存/实收/范围历史匹配，实际2996.642/s，busy201（0.1117%）为唯一未发，调度/全局在途丢弃0，峰在途737。原报告/验收failed保留，不称3000/s全计划通过。busy在引擎扫描全部500账号发送槽仍无空位时产生，每账号最多一条等受理；它表示未发送，不是服务端消息错误，也没有逐事件记录证明201均由某个阶段导致。

缓存一分钟健康检查通过，errors/fallbacks/Redis池超时/stale/短路/围栏异常/未知写入全0。hits178871、SQL500：首次和30秒后两个窗口各250次回源，符合TTL刷新；SQL池等待0。Redis池仍等待1857次/20081.399ms。审计250完整、3750页/180049扫描、匹配179799、缺失/截断/重复/消息错误/未知全0。受理P99 135.872ms、最大323.173ms，保存P99 216.284ms，排空0.050829秒；permission_check均2.485ms、RPC15.015ms、Mongo批4.188ms/checkout0.008ms/dispatch0.001ms无错。

steady资源15样本CPU均WS93.34%、social68.90%、MySQL0.55%、Redis13.31%、Mongo14.11%、Kafka25.64%（一核口径）；发压60样本均57.81%峰69.03%、RSS峰326.80MiB、快照峰1.274ms，无调度丢弃。发压器保留本轮消息记录用于审计，不能仅看其RSS增长推断业务服务泄漏。

分开记录缓存持续健康和目标吞吐：本轮前者通过、后者未严格通过。基于缓存无错误/完整性无缺口，可以继续独立的低速soak300/s600秒与后续有界故障验证，以完成缓存治理目标；这不撤销3000吞吐失败，不修改判定规则，也不证明3000/s十分钟容量。当前无需重建或调池/在途。十分钟与故障项仍待服务器执行。

### 用户改选一分钟容量测试：2500/s

用户认为十分钟过长，下一轮优先2500/s60秒，共150000条。十分钟检查延期，故障恢复仍未验证，不记完成。新增`permission_verify.py --steady-rate`仅用于steady模式，默认仍3000/s、固定60秒；指定值1～3333，避免超过200000条引擎总量上限。仍要求500账号/accepted/在途2000，保持原错误/未发/历史与缓存健康判据，不覆盖基底配置。

上传本地更新的`tools/ws-loadtest/permission_verify.py`覆盖服务器同名脚本即可，不重建业务或更改正式YAML。服务器执行：

```bash
cd /data/baiyun
python3 tools/ws-loadtest/permission_verify.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --mode steady --steady-rate 2500 --confirm-write
```

新配置仍自动存放独立验收目录，保留原三报告和双诊断。判据为150000全发/受理/保存/实收/范围历史匹配、原错误为零及缓存健康；通过仅证明该轮一分钟场景，不直接声称长期生产极限。新增配置边界/CLI不执行dry-run测试，Python最终18项通过；真实2500测试待用户执行。参考既有burst.go发送和总量约束，沿用同一引擎，不另写发压器。

### 2500/s一分钟真实验收通过

后续已读f4bffc三报告及234114900963Z四验收文件。500账号2500/s60秒、150000计划全部写入/受理/保存/实收/范围匹配，引擎与verification均passed，实际2499.896/s（窗口60.0025秒）。busy/调度/在途丢弃和所有消息错误/超时/未知/重复/逆序/异常断线全0，峰在途304。受理P99 56.797ms、保存86.388ms、实收86.129ms、排空0.050821秒，250会话范围审计完整、3250页/150250扫描、缺失/截断0。

缓存hits149056、SQL500（两轮TTL各250），错误/降级/围栏异常/未知写入/池超时/stale/短路0；Redis等待86次/377.162ms，MySQL池等待0。权限业务均1.374ms、RPC6.252ms、Mongo批2.669ms/checkout0.007ms/dispatch0.001ms均无错。steady资源14样本WS CPU均94.20%、social72.70%、MySQL0.52%、Redis13.13%、Mongo12.67%、Kafka25.58%（一核口径）；发压60样本均51.85%峰69.49%、RSS峰266.26MiB、快照峰0.958ms，无调度丢弃。不能仅凭此判定CPU瓶颈或内存泄漏。

当前可记录“一分钟2500/s场景严格通过”，不是测得最终极限或生产认证。用户希望缩短验证时间，十分钟项延期；下一步优先原recovery模式200/s共70秒/14000条，在专用测试时段显式确认共享Redis全部命令暂停2秒，先输入Redis密码再输入压测账号密码，按前文命令执行，无需改配置/重建。故障及自动恢复尚未实测，不因稳态通过而自动标记完成。

### 共享Redis短暂不可用及自动恢复真实通过

随后已读取5ad39f三报告及234915389606Z四验收文件。脚本确认`faultPauseMs=2000`，故障注入/实际触发回源/短路恢复/恢复后健康命中/消息与历史判据全部true，引擎与verification均passed。500账号、总200/s，baseline20秒4000条、fault_window20秒4000条、recovery30秒6000条，总14000全部写入=受理=保存=实收=范围历史匹配，busy/调度/全局在途限制/消息错误/超时/未知/重复/ID冲突/逆序/异常断线均0，峰在途47。

故障期缓存lookup出现49次read_timeout、429次降级回SQL，均为主动注入下预期行为，不再要求故障窗口缓存错误为零。短路开启3次（含失败恢复探测），成功恢复1次，之后07:50:03起采样窗口缓存错误/降级均0，持续出现命中，符合恢复后健康判定。SQL总1429次含429次降级、1000次普通回源；hits12533。Redis等待/池超时0，stale49与超时连接关闭一致；MySQL池等待0，SQL均0.951ms、错误0。故障时读取依然基于真实数据库，不绕过权限。

保存确认P99：baseline39.418ms、fault_window214.291ms、recovery30.959ms；受理P99分别27.317/206.037/16.916ms。恢复阶段延迟回落，故障没有触发业务确认超时或消息缺口。250会话完整、500页/14250扫描含250旧边界，匹配14000、缺失/截断/重复0。`recoverySeconds=0.050315`是末尾消息排空时间，**不是Redis故障恢复耗时**；5秒窗口日志不能据此精确断言故障解除多少毫秒后恢复。

负载阶段资源17样本CPU均WS34.25%、social20.39%、MySQL1.58%、Redis2.92%、Mongo6.55%、Kafka16.19%（一核口径），发压70样本均10.52%峰13.85%、RSS峰52.56MiB、快照峰0.167ms。此为200/s下短暂服务停顿，不是2500/s故障承载、Redis容器崩溃/重启/数据丢失、Kafka broker故障、多实例一致性或长期耐久验证。

本次用户要求的缓存降级治理、短时持续与有界故障恢复已在上述范围内完成验证；不需要为了这项验收继续盲目提速。十分钟项已延期，3000全计划/6000目标未通过结论保留。

后续用户新授权3000/s×100秒、30万条测试：工具新增steady-seconds并保留默认60秒，总量更新为有界30万，Python覆盖参数不再固定3333/s上限，而是速率最多10000、时长最多600且乘积≤300000。上传两个工具源码、命令和本地验证见[专项说明](message-loadtest-3000x100.md)。此前结果均不重判，新一轮真实结果待执行。
