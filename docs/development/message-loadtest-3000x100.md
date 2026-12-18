# 3000条/秒持续100秒压测

更新：2026-10-23。用户明确要求修改工具，按500账号、3000/s×100秒、300000条执行新一轮。工具和本地验证已完成，用户已在服务器执行并提供完整报告：实际299732条全保存/实收/范围匹配，268 busy未发，缓存健康通过、整体failed；不声称30万全发或生产极限。

## 改动与约束

复用当前`tools/ws-loadtest/burst.go`的定速调度、accepted/最终保存分开统计、范围历史审计和采样，不另写发压引擎，不改变正式业务。参考既有`BURST.md`/统计测试；IM参考项目的业务代码没有本工具总量/CLI配置机制，本次没有复制参考项目账号、配置或业务实现。

- `tools/ws-loadtest/permission_verify.py`：新增`--steady-seconds`，仅steady有效；默认仍3000/s60秒。速率1～10000、时长1～600秒，乘积最多300000。超过上限先拒绝，不登录、不发消息。
- `tools/ws-loadtest/burst.go`：消息总量硬上限由200000提高到300000，最多12阶段、每阶段600秒、总窗口1200秒等原约束不变。
- `web/src/lib/burstLoadTest.ts`：消息页面校验同步30万；HTTP接口压测的20万预算不变。
- Go/Python/前端测试：覆盖30万恰好通过、累计超1条拒绝、时间窗边界、默认参数不变和不执行dry-run；既有实时/最终统计一致性测试扩展到30万样本。

未放宽busy、generatorLate、inFlightLimited、超时、业务错误、未知结果、最终保存/实收/历史缺失/重复/截断判定。历史每会话100页、每页50条仍保留；500账号250会话、30万条平均每会话1200条，约24页加旧边界。账号更少或分布偏斜仍可能截断，应据报告处理，不能删除失败条件。

工具会保留本轮消息用于最终统计和审计，30万条比此前20万增加内存需求；继续采集generator进程CPU/RSS/GC与业务容器资源，比较是否产生发压调度丢弃/争用。该上限不是工具端无限吞吐保证。

## 上传

服务器必须覆盖两份生产工具源码：

```text
tools/ws-loadtest/burst.go
tools/ws-loadtest/permission_verify.py
```

两份缺一不可，只改Python时旧Go引擎仍会拒绝30万。可使用本轮`tools/ws-loadtest/results/ws-loadtest-3000x100-20261023.zip`，解压到已有`/data/baiyun`根目录；包内仅相关工具/测试/页面校验源码与说明，不含正式YAML、.env或凭据。前提是服务器此前工具、go.mod/go.sum及依赖已有，且可用Go构建。Python包装器每轮构建临时新引擎，当前命令不复用旧二进制。

无需重建/重启im-ws、social-rpc、Kafka、Mongo或Redis。保留服务器当前PermissionCache.TimeoutMs=200、PoolSize=64、诊断true以及其他已验证业务参数。包内web校验源码仅用于本地页面后续构建一致性，本次服务器CLI无需构建/部署前端；已有dashboard若要承接30万任务，需重启新工具并更新前端校验。

## Ubuntu运行

上传zip后：

```bash
cd /data/baiyun
unzip -o ws-loadtest-3000x100-20261023.zip -d /data/baiyun

python3 tools/ws-loadtest/permission_verify.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --mode steady --steady-rate 3000 --steady-seconds 100 --dry-run
```

检查phases为steady/rate3000/seconds100，500账号、accepted/2000、128字节及本机直连地址沿用原基底。然后真实运行：

```bash
python3 tools/ws-loadtest/permission_verify.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --mode steady --steady-rate 3000 --steady-seconds 100 --confirm-write
```

交互输入账号统一密码；发送阶段100秒，登录、建连和范围历史核验另计。此轮不注入Redis故障，不改基底JSON，生成独立config/验收目录。原server-burst目录保留report.json/resources.jsonl/generator.jsonl，permission-steady目录保留config.json/social.log/ws.log/verification.json。

目标300000全写/受理/保存/实收/范围历史匹配、未发和错误为零，缓存健康通过；同时核对保存P95/P99、在途趋势、排空与资源。未发仍failed，不能只用最终已发全部收到宣称3000/s达标。通过只说明本轮100秒场景，不代表最终极限或长期生产容量。

## 已执行的本地验证

- `go test ./tools/ws-loadtest/...`通过（34.811秒），含30万样本实时/最终精确统计一致性及已有协议/异常/审计回归。
- `go vet ./tools/ws-loadtest/...`通过，GOOS=linux GOARCH=amd64 CGO_ENABLED=0构建工具通过。
- Python单测20项、`node --test web/tests/message-burst.test.cjs`10项通过，web目录TypeScript `tsc --noEmit`通过。
- 新参数CLI dry-run核对计划30万，不登录或向业务服务器发消息。Go隔离服务及内存样本不作为真实云服务器3000/s性能结果。

本轮未修改业务源码、正式YAML、网络、数据库或中间件部署，无需额外中间件配置迁移。

## 服务器实际结果

用户确认更新包解压及参数生效后，已读server-burst-20261023T001058Z-d95009三报告及permission-steady-20261023T001019943492Z四验收文件。300000调度机会，实际299732（99.9107%）、2997.318/s，busy268（0.0893%）是唯一未发；调度丢弃/全局在途限制0、最大调度23.581ms，峰在途665。引擎和verification整体failed，不放宽原判据。

已发全部受理/最终保存/实收及历史匹配，无业务错误/写错/确认超时/未知/重复/逆序/ID冲突/异常断线。250会话完整、6112页、299982扫描含250旧边界，缺失/截断0。受理P95/P99 64.349/106.449ms，保存104.188/159.972ms、实收104.066/159.782ms，末尾排空0.101036秒。秒级前/后半待保存均140.28/149.10、已受理待保存均64.30/66.80，未见单调持续堆积，但不能据此定位268次忙的准确原因。

缓存健康检查true，hits297395、SQL1250，cacheErrors/fallbacks/围栏异常/未知写入/Redis池超时/stale/短路全0；Redis等待2071次/16330.793ms、SQL池等待0。普通回源五批各250，版本键生命周期也会造成额外回源，不将所有批次都说成30秒TTL刷新或降级故障。权限业务均2.314ms、RPC12.518ms；Mongo13636批均3.901ms、checkout0.011ms、dispatch0.001ms，均无错。

steady资源24样本CPU均WS98.53%、social74.52%、MySQL0.54%、Redis14.26%、Mongo13.37%、Kafka23.27%（100%=一核），发压100样本CPU均59.29%峰79.79%、RSS峰518.35MiB、快照峰14.442ms。30万样本工具内存较15万轮增加，不能仅看RSS认定业务泄漏；无调度丢弃也不能证明发压机与业务完全无资源争用。

可记录“接近3000/s持续100秒、299732条已发全量最终核验、保存P99约160ms”，同时保留268未发的限制。当前严格通过仍为2500/s60秒；本轮不是3000/s全目标通过，也非最终极限或长期生产容量。用户本轮请求已执行与核对完成，不自动改业务、放宽判定或重复加压。

## 后续2750/s100秒严格通过

用户选择降速而非pprof诊断。已读40f0c2三报告与permission-steady-20261023T002210966092Z四文件，500账号/128字节/accepted2000/2750×100，275000全写入/受理/保存/实收/范围历史匹配，实际2749.988/s，引擎及verification均passed。busy/调度/在途限制、所有消息错误/确认超时/未知/重复/逆序/异常断线0，峰在途547。

受理P95/P99 52.629/89.728ms、保存84.946/132.194ms、实收84.773/132.071ms，排空0.050763s。250会话完整、5705页/275250扫描含250旧边界、缺失/截断0。缓存hits272633、SQL1250，错误/降级/围栏异常/未知写入/Redis池超时/stale/短路0；Redis等待1039次/9590.333ms，SQL池等待0。RPC均9.660ms、Mongo批3.294ms无错；秒级前后半待保存均96.9/102.5、已受理待保存48.14/51.86，未见持续累积。

steady资源24样本CPU均WS96.58%、social73.54%、MySQL0.51%、Redis13.79%、Mongo15.11%、Kafka24.45%（一核口径），发压100样本CPU均56.83%峰91.60%、RSS峰499.02MiB、快照峰0.428ms，无调度丢弃。仍不能据此断言CPU唯一瓶颈或最终极限。

当前最高严格通过更新为2750/s100秒，相比旧同步1800/s100秒档位数值提升52.78%；这是综合优化版的对比，非Kafka独立A/B。3000/s100秒failed结论保留，pprof方案暂未执行，不自动开启下一轮。
