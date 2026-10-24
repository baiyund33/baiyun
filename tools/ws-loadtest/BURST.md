# 消息突发压测运行手册

2026-10-23：消息场景总量上限现为300000条，最多12阶段/单阶段600秒/总窗口1200秒不变；HTTP压测上限未改。500账号3000/s100秒使用`permission_verify.py --mode steady --steady-rate 3000 --steady-seconds 100`，必须同步新`burst.go`与Python脚本；[上传包和验证步骤](../../docs/development/message-loadtest-3000x100.md)。旧版本历史限制记录不作为当前能力，失败判据不放宽。

## 前置与启动

工具真实写入Mongo聊天消息，只用于有权测试的项目实例。默认只登录已有 `wsbench0001`～`wsbench0100`；相邻账号两两配对且需要双向好友。在线模式准备的账号没有好友关系时，页面显式勾选“检查并建立缺少的双向好友”，或配置 `ensureFriends=true`，再进行小流量核验。不会自动注册，不猜测已有账号密码。

本地PowerShell，项目根：

```powershell
go run ./tools/ws-loadtest -mode dashboard
```

另开终端：

```powershell
cd web
npm run dev -- --host 127.0.0.1 --port 3000 --strictPort
```

打开 `http://localhost:3000/loadtest/messages`。先用“小流量核验”，输入密码并确认真实写入，查看写入/确认/实收/历史是否一致，再加压。旧引擎需停止后重新启动；HTTP/WS/消息任务互斥，先停止活动任务。19090只监听本机，不加入公网Nginx或生产Compose。

## 服务器脚本（Ubuntu / Python3）

上传当前 `tools/ws-loadtest` 和项目Go源文件/依赖描述；原项目根已有源码时同步工具目录即可。根目录执行：

```bash
cd /data/baiyun
cp tools/ws-loadtest/burst.example.json /tmp/baiyun-burst.json
python3 tools/ws-loadtest/server_burst.py --config /tmp/baiyun-burst.json --dry-run
```

编辑 `/tmp/baiyun-burst.json`：示例默认本机用户8888、社交8889、历史8891、WS8890；Origin要符合WS白名单。第一次把phases改成：

```json
[
  {"name":"smoke","rate":2,"seconds":5},
  {"name":"recovery","rate":0,"seconds":5}
]
```

确认账号/好友及地址后运行：

```bash
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-burst.json --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis
```

实际容器名以 `docker ps --format '{{.Names}}'` 为准，可调整列表。脚本隐藏输入统一密码，构建到临时目录，密码仅通过子进程环境传入（不写命令参数/配置/报告），结束后清理临时二进制。具有进程检查权限的本机管理员仍可访问进程环境，勿把它描述为绝对不可见。

服务器没装Go时，在开发机交叉编译Linux二进制后上传：PowerShell项目根执行：

```powershell
$env:GOOS='linux'
$env:GOARCH='amd64'
go build -mod=readonly -o tools/ws-loadtest/ws-loadtest-linux ./tools/ws-loadtest
Remove-Item Env:GOOS,Env:GOARCH
```

在对应Linux amd64服务器：

```bash
chmod +x tools/ws-loadtest/ws-loadtest-linux
python3 tools/ws-loadtest/server_burst.py --config /tmp/baiyun-burst.json \
  --engine tools/ws-loadtest/ws-loadtest-linux --confirm-write --observe
```

也可直接执行Go引擎；凭据从 `BAIYUN_LOADTEST_PASSWORD` 读取，推荐用上面的交互包装器，避免密码进入shell历史：

```bash
go run ./tools/ws-loadtest -mode burst -burst-config /tmp/baiyun-burst.json -confirm-write
```

Ctrl+C停止并尽量保留stopped报告；引擎30分钟总预算，脚本等待40秒后才做进程终止兜底。强杀/断电可能无法生成完整报告。

## Mongo只读对照采样

单独在服务器终端运行，先于压测开始，完成后Ctrl+C停止：

```bash
cd /data/baiyun
mkdir -p tools/ws-loadtest/results
docker exec -i mongodb mongosh --quiet \
  < tools/ws-loadtest/mongo_metrics.js \
  > tools/ws-loadtest/results/mongo-burst-metrics.jsonl
```

脚本在容器内使用已有 `MONGO_INITDB_ROOT_USERNAME/PASSWORD` 认证，只输出数字指标，不输出凭据、查询正文或serverStatus全量内容。若服务器采用其他认证方式，应由管理员按现有认证方式执行该只读脚本，不改认证配置；权限不足只输出固定错误。本脚本最多600次/2秒采样，不开启profiler或注入延迟。现有Mongo镜像/初始化环境参见[Mongo部署](../../docs/deploy/mongodb.md)；此辅助脚本未在真实Mongo服务器执行验证。

`writes.ops/latency`是累计值，区间平均写延迟微秒=`Δlatency / Δops`，不是P95/P99。连接数是Mongo总连接，不是Go连接池等待时间。globalLockQueue、WiredTiger脏页/缓存和资源记录共同辅助判断，不能仅从CPU不高推断数据库有余量。Mongo写延迟正常但发送确认很慢时，还要排查权限RPC与WS推送。

## 报告与判断

包装器输出 `tools/ws-loadtest/results/server-burst-<UTC>-<随机>/report.json`；`--observe`同目录生成 `resources.jsonl`。容器CPU百分比可能多核累计超过100%，不要与面板整机百分比直接比较。原始命令退出码或解析失败写固定error，缺失指标不补零。

页面导出JSON保存完整报告；“导出服务器脚本配置”只保存参数，无密码。Go直接入口报告为 `tools/ws-loadtest/results/burst-<runId>.json`。

1. 先看实际写入和busy/generatorLate，确认预期流量真的发出。
2. 同时看确认/实收/超时/业务错误与成功样本P95/P99。
3. 对齐各阶段startedAt和Mongo/资源记录，分辨数据库、权限RPC、网络或压测端限制。
4. 停发后看缺口是否回落、晚确认与历史匹配；历史核验截断仅记未核实。
5. 只在实际写入高峰与Mongo耗时/队列变化相关、排除其他路径后，才讨论数据库写瓶颈及Kafka缓冲收益。队列不能提高数据库长期处理能力。

默认不清理消息，不执行删除卷/清空数据库。测试数据可按报告runId对应内容前缀辨认，清理须另行明确范围和授权。

详细指标和验证矩阵见[开发说明](../../docs/development/message-burst-loadtest.md)。

## 本次1000条/秒场景的服务器本机直连对照

对应用户报告 `20261021T092210Z-8c43c89e3ef1`：500账号，baseline20×15秒、burst1000×10秒、recovery0×15秒、sustained100×30秒，正文128字节，超时10000ms，排空60秒，核验100页，ensureFriends=true。只改变发压位置及四个业务端点，Origin保持WS白名单值。先停止本地工具的真实负载，避免两轮叠加。不要用工具目录上传覆盖已经修复的正式YAML或Compose。

Ubuntu服务器项目根，已同步完整tools/ws-loadtest并有Python3及项目所需Go工具链：

```bash
cd /data/baiyun
cp tools/ws-loadtest/burst.example.json /tmp/baiyun-burst-local.json
python3 - <<'PY'
import json
from pathlib import Path
p = Path('/tmp/baiyun-burst-local.json')
c = json.loads(p.read_text())
c.update(users=500, drainSeconds=60, ensureFriends=True)
for stage in c['phases']:
    if stage['name'] == 'burst':
        stage.update(rate=1000, seconds=10)
p.write_text(json.dumps(c, indent=2) + '\n')
print('users:', c['users'], 'planned:', sum(x['rate'] * x['seconds'] for x in c['phases']))
PY
python3 tools/ws-loadtest/server_burst.py --config /tmp/baiyun-burst-local.json --dry-run
```

预期500账号、13300条计划。示例四地址已经是127.0.0.1:8888/8889/8891和ws://127.0.0.1:8890/ws；Origin保持https://im.heiyao.icu。这绕过公网/Nginx/TLS，但保留业务鉴权、权限RPC、Mongo存储与在线推送。若服务端口未按仓库Compose映射，先核对docker compose ps和实际配置，不能任意修改业务端口。

```bash
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-burst-local.json --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis
```

交互输入原有500账号的统一密码，完成后保存该批目录的report.json和resources.jsonl。服务器没有Go时按前文交叉编译/--engine流程，不必部署dashboard或前端。采集Mongo指标可在另一个终端使用前文只读脚本。

公网基线：突发7604条/760.4条每秒、2396未发、253超时全晚到，确认P95/P99 3716.20/14967.79ms、接收26864.66/29091.08ms，最终历史全部匹配。比较实际速率、超时/晚确认、实收P95/P99和错误/核验，不能只比目标速率。同机发压也占服务器CPU，路径同时绕过了TLS/Nginx，所以即使本机改善也不把全部收益直接归因于带宽。

以上是操作指导，本轮未在服务器执行；实际对照结果待用户提供。

## 统计V2升级与原参数重测

把完整 `tools/ws-loadtest` 同步到服务器（包含generator_stats.go和各平台process_usage文件），不覆盖正式业务YAML或Compose。运行中的旧本地dashboard需在空闲后重启；服务器Python默认每轮重新构建引擎，无须重建业务容器。若使用--engine预编译文件，必须上传最新Linux二进制，否则仍在运行旧统计。

本轮继续使用已有 `/tmp/baiyun-burst-local.json`，核对500账号、128字节、baseline20×15、burst1000×120、recovery0×15、sustained100×30、drain60、timeout10000，计划123300。不要直接使用默认示例（默认100账号、500×10），也不要增加超时或放宽调度预算。

```bash
cd /data/baiyun
python3 tools/ws-loadtest/server_burst.py --config /tmp/baiyun-burst-local.json --dry-run
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-burst-local.json --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis
```

新版启动输出应有“统计版本=2”。结束后保存新目录的report.json、resources.jsonl、generator.jsonl。报告statisticsVersion=2、percentilesFinal=true；运行中只有轻量计数，P95/P99结束后精确计算。对比旧轮突发112669/120秒、generatorLate7331、后续generatorLate553；仍有调度滞后时查看generator的CPU/GC/快照耗时和stage.maxScheduleLagMs，不把未到达服务器的流量算成服务器失败，也不把failed改成passed。

发压进程CPU 100%代表一个核，缺失CPU字段表示未提供；LinuxRSS与Go堆不是同一个概念。GC指标为累计值，按窗口做差，暂停CPU秒不是墙钟单次停顿。诊断字段不含环境或凭据。样本和旧报告是用户数据，不自动清理。


## Kafka受理与最终保存统计V3（2026-10-22）

最新代码输出statisticsVersion=3，受理accepted、保存确认acknowledged、独立实收received分别计数，三个延迟独立采样；受理不替代落库或实收，未知结果不自动重发。旧配置保持默认waitFor=stored，原目标/窗口不变。

可选配置waitFor=accepted在获得受理后继续发压，maxInFlight=0沿用账号数，可显式设1～20000限制派发未保存确认任务。上限阻挡计inFlightLimited且目标不达标仍failed，不能把忙/上限未发出当服务器丢失。同ID的Kafka重放只增加重复计数、不重复增加吞吐；历史重复数据库记录、ID冲突或未完成缺口仍失败。

新增burst.kafka.example.json：500账号、106000条本机示例，accepted/2000；不自动创建账号或好友。先dry-run、小流量完整性核验，再在用户自行确认Kafka实际开启后运行。当前只有模拟验证，未开启业务或执行真实压测。[完整配置、命令与指标边界](../../docs/development/kafka-message-loadtest.md)。更新本机dashboard需先停止无任务的旧进程后重启，同一19090端口不重复启动；Python默认临时构建最新源码。
