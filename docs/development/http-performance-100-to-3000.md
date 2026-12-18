# 好友列表从约 100 QPS 到约 3000 QPS：操作与学习复盘

整理日期：2026-10-21。硬件由用户提供：4 核、4GB 内存、公网带宽 3Mbps。本文依据当前代码、配置、用户截图和终端输出整理；服务器操作及真实压测由用户执行，代理没有远程代测。

先明确结论：**最后测到的是服务器本机直连好友 API、单账号同一分页、缓存开启条件下，持续 120 秒约 3121 QPS。不是公网已达到 3000，也不是整个 IM 系统的容量。**

## 一、先看完整变化，再学习每一步

测试接口：`GET /api/social/friends?page=1&pageSize=20`。

| 阶段 | 测试条件与主要变更 | 代表结果 | 能说明什么 |
| --- | --- | --- | --- |
| 0 | 浏览器发请求，经本地 Vite 到服务器 | 50 并发约 18～20 QPS，P95 约 3.4 秒 | 包含浏览器发送前排队，不能直接作为后端容量 |
| 1 | 换成本机 Go 工具直接请求服务器域名，数据库仍走公网映射 | 10 并发约 97.36 QPS；50 并发 85.77 QPS | 排除部分浏览器干扰后，仍存在服务端/依赖耗时 |
| 2 | social-rpc 访问 MySQL 改为 Docker 内网 | 10 并发 205.62 QPS；50 并发 174.25 QPS | 同条件对照支持数据库访问路径优化有收益 |
| 3 | user-rpc 访问 MySQL 也改为 Docker 内网 | 10 并发 325.79 QPS；50 并发 463.94 QPS | 不能只优化好友关系查询，还要处理昵称 RPC 的数据库访问 |
| 4 | 加入整页 Redis 缓存，并修复 RPC 发现地址；公网 Go 工具测试 | 120 秒：20 并发 788.68，30 并发 859.50，50 并发 836.84 QPS | 公网链路进入约 800～860 平台，不证明后端极限 |
| 5 | 在服务器运行 wrk，直连本机 8889，绕过公网/Nginx/TLS | 20 并发 2676.18，30 并发 2549.43，50 并发 3120.59 QPS | 该接口后端已测吞吐超过 3000；不代表公网容量 |

这里有两类变化：一类是**业务运行效率改善**，如内网数据库与缓存；另一类是**测量边界改变**，如绕过浏览器、公网与 Nginx。不能说“加入 Redis 就让同一个场景从 100 变成 3000”，也不能把不同阶段的倍数当成严格因果实验。

### 每阶段提升多少：统一取 50 并发档位

为避免拿不同并发的最高值相比较，下表统一取各阶段的 **50 并发**。它是历史实测结果的数值对照，不是严格控制所有变量的因果实验：早期 Go 测试每档约 30 秒，后期公网和本机测试为 120 秒；工具、网络路径、错误比例等也存在差异。

| 阶段操作 | 前一阶段 → 本阶段 QPS | 增加 QPS | 相对前阶段提升 | 达到前阶段的倍数 | 收益归属与限制 |
| --- | ---: | ---: | ---: | ---: | --- |
| 浏览器/Vite 改为独立 Go 直连域名 | 约 18～20 → 85.77 | 约 +65.77～67.77 | 约 +329%～377% | 约 4.29～4.77 倍 | **更换测量方式**，不能算后端代码提速；初值仅近似范围 |
| social-rpc 的 MySQL 改走 Docker 内网 | 85.77 → 174.25 | +88.48 | **+103.16%** | **2.03 倍** | 数据库访问路径优化后的观察结果 |
| user-rpc 的 MySQL 也改走 Docker 内网 | 174.25 → 463.94 | +289.69 | **+166.25%** | **2.66 倍** | 昵称批量查询下游也不再绕公网数据库映射 |
| 整页 Redis 缓存 + RPC 服务名直连修复 | 463.94 → 836.84 | +372.90 | **+80.38%** | **1.80 倍** | 组合变更后的观察结果；未单独测出 Redis、RPC 地址各自贡献，测试时长也变长 |
| 公网 Go 压测改为服务器本机 wrk 直连 API | 836.84 → 3120.59 | +2283.75 | **+272.90%** | **3.73 倍** | **更换工具和测量边界**，绕过公网/Nginx/TLS；不是新增代码带来的提升 |

例如 `85.77 → 174.25`：

```text
QPS 增量 = 174.25 - 85.77 = 88.48
相对提升 = (174.25 - 85.77) ÷ 85.77 × 100% ≈ 103.16%
结果倍数 = 174.25 ÷ 85.77 ≈ 2.03 倍
```

“达到原来的 2.03 倍”与“增加约 103%”描述同一结果，不要误写成增加 203%。各阶段百分比也不能直接相加得到总提升。

### 累计变化与无法单独量化的操作

| 对照范围（均取 50 并发） | 累计 QPS 变化 | 增加 QPS | 相对提升 | 结果倍数 |
| --- | ---: | ---: | ---: | ---: |
| 独立 Go 公网初始 → 后期 Go 公网 | 85.77 → 836.84 | +751.07 | +875.68% | 9.76 倍 |
| 独立 Go 公网初始 → 最后本机 wrk API | 85.77 → 3120.59 | +3034.82 | +3538.32% | 36.38 倍 |

第二行只是**跨测试边界的累计数值差异**，不能写成“业务代码优化了 36 倍”。标题中的约 100 QPS 是阶段 1 的概括；计算采用实际 50 并发值 85.77，而非把标题近似值当精确分母。

以下操作很重要，但没有独立的前后对照，不能编造各自增加多少 QPS：

- **持久化共享网络**：让内网路径在容器重建后仍然有效，是连接优化的运行前提；不是又一份可重复累加的提速。
- **MySQL lower_case_table_names 恢复**：恢复数据库启动，不存在该故障状态下可比较的正常业务吞吐。
- **RPC 服务名直连**：修复 API 连接不可达地址；后续与缓存一起测试，无法拆分独立收益。
- **确认 3Mbps 公网限制**：帮助解释和定位平台，本身没有修改服务器带宽。
- **未来升级公网带宽或优化 Nginx**：本次尚未执行，不能填写预计收益作为实测数据。

初始与后期失败比例不同，表中 QPS 仍沿用各工具“完成请求数/耗时”的口径，包含完成的失败请求；不能直接当作精确成功业务吞吐。评估时应同时查看后文错误数和 P95/P99。

## 二、先理解好友列表原本经过哪些地方

打开 [ListFriendsLogic](../../apps/social/rpc/internal/logic/listfriendslogic.go)，找到 `ListFriends`、`loadFriends` 和 `getFriendNames`。

```text
客户端 GET /api/social/friends
  → social-api：从登录身份取得用户 ID
  → social-rpc.ListFriends：校验用户和分页
  → loadFriends
      → MySQL：COUNT 好友总数
      → MySQL：查询本页好友关系
      → UserRpc.GetUsers
          → user-rpc 访问 MySQL：批量查询昵称
      → 组合 list、total
  → 返回 JSON
```

关键学习点：好友关系和昵称来自不同查询。即使它们最终使用同一台 MySQL，social-rpc 与 user-rpc 仍有各自的连接配置。因此只改一个服务，另一段仍可能走慢路径。

这里的 GetUsers 是一次批量获取昵称，不是循环调用多次 RPC。不要没有证据就把问题归为 N+1 查询。

## 三、约 100 QPS 时如何定位问题

### 1. 先更换压测入口

浏览器模式的高延迟中，有明显的发送前排队/连接等待。于是增加了本地 Go 直连工具，让浏览器只负责控制和展示，由 Go 发 HTTP 请求。

- [httpbench.go](../../tools/ws-loadtest/httpbench.go)：请求、连接池、逐档并发、分段耗时、错误统计。
- [httpbench_dashboard.go](../../tools/ws-loadtest/httpbench_dashboard.go)：登录一次后启动测试，控制开始/停止。
- [GoHttpLoadTestPage.tsx](../../web/src/pages/GoHttpLoadTestPage.tsx)：参数、状态、指标及报告导出。

工具代码关闭环境代理、使用连接复用，按并发设置连接池，并正常尝试 HTTP/2；实际公网报告中协议是 HTTP/1.1。完整方法见 [Go HTTP 压测工具](http-go-loadtest.md)。

这一步是减少测量干扰，不等于已经优化数据库。

### 2. 沿同一个 trace 看日志

用户提供过如下同链路日志：

| 环节 | 观察耗时/结果 |
| --- | --- |
| `SELECT COUNT(*) FROM friend WHERE user_id=17` | 1798.8ms |
| 好友分页查询 | 202.4ms，随后 context canceled |
| 社交 ListFriends RPC | 2002.1ms |

这表明该次请求主要预算耗在好友 SQL 访问阶段，约 2 秒后取消；当次还没有完成后面的昵称查询。默认超时和观察值吻合，但没有把超时调长来掩盖慢访问。

**sqlx 日志耗时不等于 MySQL 纯执行时间。** 它可能包含连接池等待、建连、网络往返及数据库内部等待。看到 1798ms，不能直接断言是 COUNT 扫描慢。

### 3. 核对索引，不盲目加

用户执行了 `SHOW INDEX FROM friend`，截图确认已有唯一联合索引 `(user_id, friend_user_id)`，首列可用于 user_id 条件。此前两条 EXPLAIN 的完整结果没有提供，所以没有据此新增索引或宣称执行计划已优化。

这次主要收益来自访问路径与缓存，并非已经实施某个新索引。

## 四、把 MySQL 公网连接改成容器内网

### 1. 原来慢路径是什么

两个 RPC 原配置都指向数据库服务器公网地址与发布端口 `50150`。MySQL 实际在同机 Docker 中，继续绕公网映射没有必要。

调整后：

```text
social-rpc → mysql:3306
user-rpc   → mysql:3306
```

`3306` 是容器内部 MySQL 端口；外部管理工具使用的宿主机映射 `50150` 不必删除。`mysql` 是服务名称，不是固定容器 IP。

修改文件：

- `apps/social/rpc/etc/social.yaml`：`Mysql.DataSource`。
- `apps/user/rpc/etc/user.yaml`：`Mysql.DataSource`。

只替换 DSN 的 `@tcp(...)` 中地址，保留实际账号、密码、库名、字符集和其他参数。以下仅说明格式，不能把占位凭据当成真实配置：

```text
<原账号>:<原密码>@tcp(mysql:3306)/<原业务库>?<原连接参数>
```

### 2. 为什么不能直接改成 mysql

最初输出显示 social-rpc 在 `baiyun_default`，MySQL 在 `by_default`。它们来自两份 Compose，不会因为运行在同一台机器就自动有服务名解析和互通。

最终用一个外部网络 `baiyun_shared` 连接两个项目，并保留各自默认网络。实际持久化步骤见 [MySQL 共享网络](../deploy/mysql-network.md)。

业务 Compose `/data/baiyun/docker-compose.yml` 的两个 RPC 已配置：

```yaml
    networks:
      - default
      - db-shared
```

两份 Compose 的顶层均声明：

```yaml
networks:
  db-shared:
    external: true
    name: baiyun_shared
```

`db-shared` 是文件中使用的配置名称，真正 Docker 网络名为 `baiyun_shared`。MySQL 所属 `/data/by/docker-compose.yml` 需要在其 mysql 服务加入对应网络，不能只在顶层声明而不让服务使用它。

### 3. 对应操作与核对

以下是过程中的关键命令，不代表现在需要重新创建已存在网络。先确认并备份实际 Compose、数据库挂载；网络不存在时才创建。

```bash
docker network inspect baiyun_shared
# 仅不存在时执行：
docker network create baiyun_shared

cd /data/baiyun
docker compose config --quiet
docker compose up -d --no-deps --no-build --pull never user-rpc social-rpc

cd /data/by
docker compose config --quiet
docker compose up -d --no-deps --no-build --pull never mysql

docker inspect --format '{{.Name}}: {{range $name, $net := .NetworkSettings.Networks}}{{$name}} {{end}}' user-rpc social-rpc mysql
```

用户已提供三容器共有 `baiyun_shared` 的输出。原数据卷、挂载路径、镜像及数据库内容保持不变；网络配置变化用 `up` 应用，单纯 `restart` 不会应用新的网络声明。

逐步优化后，先看到约 205 QPS，再看到约 464 QPS。记录的是不同阶段的代表档位，不要求每个并发档位都按相同比例增长。

## 五、加入 Redis：省掉整条重复查询

### 1. 缓存放在社交 RPC 中

当前 `ListFriends` 调用 [readcache.Load](../../pkg/readcache/cache.go)。缓存保存最终 `ListFriendsResponse` 整页，包括好友信息和 total；命中后无需执行好友两条 SQL，也无需调用 UserRpc.GetUsers。

```text
ListFriends
  → Redis 有有效整页：解码返回
  → 无有效数据/Redis故障：loadFriends 回源
  → 回源成功且版本没变：尝试缓存，再返回
```

开发文件职责和详细教学见 [六阶段 Redis 学习](redis-cache/README.md)。这次没有改 proto 或 HTTP 响应协议，也没有把聊天权限改成依赖好友显示缓存。

### 2. 缓存为什么不串用户、不串分页

数据键包含用户、页码、每页条数，并追加好友与昵称版本：

```text
baiyun:read:v1:version:friends:17
baiyun:read:v1:version:profiles
baiyun:read:v1:data:friends:17:page:1:size:20:<好友版本>:<昵称版本>
```

版本是随机标记，不是 JWT。默认页数据 TTL 为 60～74 秒；旧版数据键最终过期，版本键不设置 TTL。

### 3. 数据变化后做了什么

| 成功业务操作 | 缓存处理 |
| --- | --- |
| 单向删除好友 | 更新操作者 friends 版本 |
| 接受好友申请并提交事务 | 更新双方 friends 版本 |
| 实际修改昵称 | user-rpc 更新共享 profiles 版本 |
| 删除用户 | 更新共享 profiles 版本 |
| 失败/回滚、只改手机号 | 不按成功昵称/关系变化去失效 |

回填前用 Lua 比较版本，避免旧查询晚返回后重新填入过时数据。Redis 脚本只保证 Redis 内部步骤原子执行，不是跨 MySQL/Redis 事务；失效失败仍可能在剩余 TTL 内显示旧副本。

### 4. 为什么不让 Redis 故障拖垮接口

- 单操作默认 100ms，禁用自动重试。
- 失败后本进程约 2 秒冷却，读取回源，失效仍尽力尝试。
- singleflight 合并同一进程、同一键的并发回源，不是分布式锁。
- 单个等待者取消不取消其他人共享的查询，回源仍有独立 2 秒预算。
- SQL/RPC 错误不缓存，损坏 JSON 重新回源。

这些措施减少额外故障影响，不保证回源后的数据库一定能承受所有流量。

### 5. 服务器接入

Redis 也要加入 `baiyun_shared`，两个 RPC 连接同一个 `redis:6379` 和相同前缀。两个 RPC 共同读取服务器 `/data/baiyun/.env` 中的配置：

```dotenv
BAIYUN_READ_CACHE_ENABLED=true
BAIYUN_READ_CACHE_HOST=redis:6379
BAIYUN_REDIS_PASSWORD=<实际Redis密码>
```

真实密码不提交仓库。示例中的占位值不能直接使用；无认证才留空。Compose 环境开关会覆盖 YAML Enabled，旧 user.Redisx 不是新缓存的配置来源。

源码变化要构建，环境变化要 up 重建：

```bash
cd /data/baiyun
docker compose config --quiet
docker compose build user-rpc social-rpc
docker compose up -d --no-deps --no-build --pull never user-rpc social-rpc
```

用户后续确认 Redis 已开启，并提供了压测截图；尚未提供本接口精确命中率、完整缓存键检查或全部写后失效验收，不能只靠吞吐提升替代这些验证。详细认证和检查见 [Redis 部署](../deploy/redis.md)。

## 六、部署中遇到的两个问题

### 1. 覆盖配置后 MySQL 无法启动

日志：`Different lower_case_table_names settings for server ('0') and data dictionary ('1')`。

原数据目录按 1 初始化，新启动参数却使用 0。恢复 `/data/by/docker-compose.yml` 中 mysql 的参数：

```yaml
command: --lower-case-table-names=1
```

已有 command 时合并原参数，保留数据挂载。`up` 应用后，用户确认 MySQL 恢复。没有删除数据卷或重新初始化；`skip-host-cache` 的弃用警告不是此次退出原因。见 [MySQL 恢复步骤](../deploy/mysql.md)。

### 2. 登录请求连接到不可达的 RPC 地址

页面报 `dial tcp 172.22.0.2:8080: i/o timeout`。这说明 API 连接所选 RPC 地址失败，不是已经证明密码错误。双网络下自动注册地址选到另一网卡是候选原因，未远程核对网卡与注册项确认。

本次单机 Compose 改为客户端使用服务名直连：

| 配置文件 | 客户端块与地址 |
| --- | --- |
| apps/user/api/etc/user.yaml | UserRpc → user-rpc:8080 |
| apps/social/rpc/etc/social.yaml | UserRpc → user-rpc:8080 |
| apps/social/api/etc/social.yaml | SocialRpc → social-rpc:8081 |
| apps/im/rpc/etc/im.yaml | UserRpc → user-rpc:8080；SocialRpc → social-rpc:8081 |
| apps/im/api/etc/im.yaml | ImRpc → im-rpc:8082 |
| apps/im/ws/etc/im.yaml | SocialRpc → social-rpc:8081 |

例如客户端原 Etcd 块替换成：

```yaml
UserRpc:
  Endpoints:
    - user-rpc:8080
```

RPC 服务端 Etcd 注册仍保留，客户端直连不依赖其发现结果。上传上述六份配置后，用户执行了：

```bash
cd /data/baiyun
docker compose restart social-rpc user-api social-api im-rpc im-api im-ws
```

后续真实测试能够登录并执行查询。并未因此证明旧 IP 超时的全部原因，也不能把这一阶段的收益全部归给 Redis。正式 YAML 仍被 Git 忽略，服务器配置与本地开发配置不能不加区分整目录覆盖。

## 七、公网约 850 QPS 时，为什么没有继续盲改代码

用户提供的缓存启用后 120 秒结果：

| 并发 | 完成请求 | 失败 | 正常收尾取消 | QPS | P95 / P99 |
| --- | ---: | ---: | ---: | ---: | --- |
| 10 | 52956 | 0 | 10 | 441.25 | 35.18 / 52.08ms |
| 20 | 94642 | 0 | 20 | 788.68 | 40.90 / 60.19ms |
| 30 | 103153 | 0 | 30 | 859.50 | 59.97 / 247.97ms |
| 50 | 100451 | 3 | 40 | 836.84 | 252.83 / 287.87ms |

50 档的 3 个失败为超时，成功率四舍五入显示 100%，并非精确零失败。到时取消的在途请求由工具单列，不与失败混算。

用户同时反馈 CPU 峰值约 60%，但未确认是整机还是某容器口径。CPU 没满也可能等网络、锁或连接；docker stats 的 100% 通常对应约一个逻辑 CPU 核，不能直接当四核整机占满。

1Panel 的“网络：所有”显示约 3.48MB/s，是多个网卡汇总，可能包含 Docker 转发重复计数，不能当作公网带宽。

腾讯云截图进一步显示**公网出带宽峰值 3.074Mbps**，与 3Mbps 规格接近。它支持带宽限制假设，但整段时间的峰值不能证明整个压测窗口持续饱和，需缩小时间查看。

单位必须分清：1 字节为 8 比特，3Mbps 约等于 375KB/s（十进制近似），不是 3MB/s。

## 八、服务器本机直连 API：复现操作

### 1. 为什么选 127.0.0.1:8889

根 Compose 已将 social-api 的 8889 发布到宿主机。服务器请求 `http://127.0.0.1:8889` 保留 API→RPC→Redis/MySQL，绕过公网、Nginx、TLS；不要把它理解成只测了 Redis。

同机压测端也会占 CPU、内存，与业务争资源；结果是本机测试条件下的能力，不是独立内网压测机的最终容量。

### 2. 安装工具及代理问题

适用 Ubuntu 服务器 Bash，用户以 root 登录：

```bash
apt-get update
apt-get install -y wrk python3
```

过程中 apt 卡在 `127.0.0.1:7890` 代理。按 Ctrl+C 后，仅本次命令绕过环境代理及 APT 代理：

```bash
env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY \
    -u all_proxy -u ALL_PROXY \
  apt-get -o Acquire::http::Proxy=DIRECT \
          -o Acquire::https::Proxy=DIRECT update

env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY \
    -u all_proxy -u ALL_PROXY \
  apt-get -o Acquire::http::Proxy=DIRECT \
          -o Acquire::https::Proxy=DIRECT install -y wrk python3
```

这不修改永久代理配置，也不重启项目服务。工具参数以实际安装版本为准；本次用户没有提供 wrk 版本输出，本文不虚构版本号。

### 3. 登录一次，预检并预热

以下在同一个交互 SSH 终端执行，要求实际账号存在；示例账号沿用此前测试，密码交互输入，不出现在命令历史中。失败时 BENCH_TOKEN 不应继续使用。

```bash
export BENCH_TOKEN="$(python3 - <<'PY'
import getpass
import json
import urllib.request

opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
body = json.dumps({
    "phone": "18188888888",
    "password": getpass.getpass("请输入压测账号密码：")
}).encode()
request = urllib.request.Request(
    "http://127.0.0.1:8888/api/user/login", data=body,
    headers={"Content-Type": "application/json"}
)
with opener.open(request, timeout=10) as response:
    token = json.load(response).get("accessToken")
if not token:
    raise SystemExit("未取得登录令牌，停止测试")
print(token)
PY
)"

python3 - <<'PY'
import os
import json
import urllib.request

token = os.environ.get("BENCH_TOKEN", "")
if not token:
    raise SystemExit("没有登录令牌，停止测试")
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
request = urllib.request.Request(
    "http://127.0.0.1:8889/api/social/friends?page=1&pageSize=20",
    headers={"Authorization": "Bearer " + token}
)
with opener.open(request, timeout=10) as response:
    result = json.load(response)
    print("HTTP状态：", response.status)
    print("好友总数：", result.get("total"))
PY
```

预检应返回 200，且实际结果是期望账号的数据。失败则停止，不能拿 401/500 的高 QPS 当业务成功吞吐。环境变量只供当前终端和子进程使用，不回显令牌、不导出含凭据的环境截图。

### 4. Lua 设置认证及 P95/P99

```bash
cat > /tmp/baiyun-friends-bench.lua <<'LUA'
local token = os.getenv("BENCH_TOKEN")
assert(token and token ~= "", "缺少 BENCH_TOKEN")
wrk.headers["Authorization"] = "Bearer " .. token
wrk.headers["Accept"] = "application/json"

done = function(summary, latency, requests)
    io.write(string.format(
        "\nP95: %.2f ms\nP99: %.2f ms\n",
        latency:percentile(95) / 1000,
        latency:percentile(99) / 1000
    ))
end
LUA
```

wrk 的延迟单位为微秒，这里除以 1000 转为毫秒。[wrk 官方用法](https://github.com/wg/wrk)及[脚本接口](https://github.com/wg/wrk/blob/master/SCRIPTING)可对照阅读。

### 5. 逐档运行，保持相同条件

```bash
wrk -t2 -c20 -d120s --timeout 5s --latency \
  -s /tmp/baiyun-friends-bench.lua \
  'http://127.0.0.1:8889/api/social/friends?page=1&pageSize=20'
```

分别把 `-c20` 改为 `-c30`、`-c50`，每档运行完成再进行下一档。

| 参数 | 含义 |
| --- | --- |
| -t2 | 2 个压测线程，不是 2 个业务用户 |
| -c20 | 保持 20 条 HTTP 连接，不是每秒只发 20 次 |
| -d120s | 持续 120 秒 |
| --timeout 5s | 请求超时设置，不是 TTL |
| --latency | 展示延迟分布 |
| -s | 使用上述 Lua，携带登录身份 |

另一终端查看：

```bash
docker stats social-api social-rpc user-rpc redis mysql
```

结束后在原终端执行 `unset BENCH_TOKEN`。Lua 文件本身不含令牌，无需上传正式服务。

## 九、本机实际结果与正确结论

| 并发 | 请求总数 | QPS | 平均延迟 | P95 | P99 | 传输速率 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 20 | 321335 | 2676.18 | 7.68ms | 15.18ms | 22.12ms | 726.54KB/s |
| 30 | 306114 | 2549.43 | 12.20ms | 25.33ms | 37.14ms | 692.13KB/s |
| 50 | 374726 | 3120.59 | 16.35ms | 31.58ms | 44.40ms | 847.19KB/s |

来源：用户提供 wrk 终端输出，每档约 120 秒。贴出的输出没有连接错误、超时或异常状态提示，但当前 Lua 不逐个验证 JSON 业务语义、返回身份与数据正确性；不能把它描述成完整业务可靠性验收。

20 并发时每响应接收量约为 `726.54KB/s ÷ 2676.18 ≈ 0.27KB`，是该工具看到的响应规模估算，不是数据库记录大小。50 并发传输约 847KB/s，按十进制近似已为 6.8Mbps，超过 3Mbps 公网规格。同一响应若经公网发送，带宽会形成约束；实际 TLS/HTTP 头、压缩、其他站点流量和协议都会影响可达到的 QPS。

最终结论：

- 好友列表后端在这组条件下已测到约 3121 QPS，超过原定 1000 目标；尚未测得极限。
- 公网约 850 与本机约 3000 不是同一个测试边界，差值包含公网、入口协议及不同工具开销。
- Redis减少数据库调用，Docker内网减少依赖访问绕行；本机对照让我们看到后端能力，不能把测量方式变化描述成新增业务优化。
- 30 档略低于 20 档并不证明固定退化；重复测试、资源采样和相同数据条件才支持进一步判断。
- 服务器 CPU 峰值约 60% 来自用户陈述，wrk 各轮分核/容器资源明细尚未提供。

## 十、还没做什么，后续怎样继续

### 后续补充：100账号服务器实测超过3700QPS

2026-10-21用户运行新增[多账号Python+wrk脚本](http-server-multi-loadtest.md)，100账号全部登录成功并覆盖，总并发20/30/50、每档120秒：

| 并发 | QPS | P95 / P99 | HTTP2xx / HTTP响应数 |
| --- | ---: | --- | ---: |
| 20 | 3071.72 | 12.27 / 17.61ms | 368778 / 368778 |
| 30 | 3371.45 | 16.45 / 22.26ms | 404836 / 404836 |
| 50 | 3768.76 | 24.07 / 31.63ms | 452352 / 452352 |

最高3768.76QPS是后续已观察能力，尚未测出极限。与原本单账号3120.59比较时，账号数据量、缓存冷热、Lua回调与时间均不同，不能宣称多账号必然更快。与公网100账号971.53相比，本机绕过公网/Nginx/TLS，不能直接按倍数归因为某项代码优化。三档累计1225966次HTTP响应全部2xx，不逐响应验证业务JSON；仍需确认好友数量、缓存命中及资源明细。

下方待办为后续验收方向，多账号同机基本运行已由上述输出证实，不再作为脚本尚未执行的阻塞。

| 待验证 | 目的 |
| --- | --- |
| 本机请求 Nginx HTTPS、保留域名与证书 | 在不经过公网的条件下量化入口开销；尚未执行 |
| 云公网出带宽与压测时间精确对齐 | 确认持续饱和，而非仅时间范围内峰值 |
| 同工具、相同 RPC 连接方式下关闭/开启缓存对照 | 分离 Redis 收益与其他配置收益 |
| 多账号、不同分页、不同好友数量 | 避免单账号热缓存代表所有业务 |
| 接受/删除好友、改昵称后重新查询 | 验证缓存失效正确性 |
| 延长稳定性测试并记录资源 | 发现内存增长、连接泄漏、周期性回源尖峰 |
| WS消息端到端延迟/实收/断线测试 | 好友HTTP查询不代表聊天能力 |

现有 Go 页面每档最多 120 秒；若要连续 10～30 分钟，需扩展工具或用 wrk 的时长参数，不能在当前页面直接填写超限值。

后续仍应根据测量决定是否改代码或升级带宽。没有证据时，不盲目增加数据库连接数、缓存更多数据、引入 Kafka 或通过放宽超时让错误消失。

## 十一、这次最值得记住的学习方法

1. **先确认测到了什么。** 浏览器QPS、公网QPS、本机API QPS不是同一个概念。
2. **沿调用链找证据。** HTTP→RPC→SQL，用 trace 串联，避免凭某一条慢日志猜原因。
3. **先修不必要的访问路径。** 同机数据库内网访问，比先引入复杂架构更容易理解和验证。
4. **缓存要同时设计失效。** 只会 GET/SET 不够，还需要处理写入、并发回填和故障。
5. **配置也是系统的一部分。** 网络、启动参数、认证、正式YAML覆盖都可能让正确代码无法运行。
6. **看吞吐也看错误与尾延迟。** 页面四舍五入的100%不是绝对零错误，高并发不等于更高有效吞吐。
7. **每次只改变一个主要变量。** 本次部分阶段同时变更配置，后续应补更严格的对照实验。

相关资料：[Redis 六阶段学习](redis-cache/README.md) · [缓存实现概览](redis-friend-cache.md) · [MySQL 网络](../deploy/mysql-network.md) · [Redis 部署](../deploy/redis.md) · [后端 Compose](../deploy/backend-compose.md) · [本轮任务记录](../tasks/2026-10-21.md)。
