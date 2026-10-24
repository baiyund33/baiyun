# Go直连HTTP逐档压测

## 为什么增加这个工具

此前浏览器压测中，50并发样本在发送之前等待约1.82秒，而等待响应约105ms；不能直接把约20QPS当成后端极限。本工具由本机Go直接请求服务器域名，绕过浏览器业务请求调度、Vite业务代理和系统HTTP代理。前端只发送配置、读取控制状态，不转发压力请求。

当前支持单账号对照及多账号均匀轮询，均为固定只读路径的闭环负载，每个worker完成后再发下一个；不是固定目标RPS或开放负载，不测WS消息吞吐。每档使用新的连接池、无预热，Redis缓存可跨档变热；不能当所有场景容量承诺。清单导入、独立登录与覆盖统计见[多账号说明](http-multi-account-loadtest.md)。

## 文件与调用链

- `web/src/App.tsx`：`/loadtest`使用新Go页面，旧浏览器工具移至`/loadtest/browser`，WS仍是`/loadtest/ws`。
- `web/src/pages/GoHttpLoadTestPage.tsx`：站点/账号/路径/档位配置、每秒轮询、开始/停止、指标表、客户端耗时、手工服务器观测与导出。只保留公开运行状态；密码输入成功提交后清空，不存localStorage。
- `web/src/api/wsLoadtest.ts`：复用已有本机控制请求，新增`http/start/status/stop`；旧引擎404明确提示更新。
- `tools/ws-loadtest/dashboard.go`：复用127.0.0.1:19090、Host/Origin/随机密钥校验；HTTP和WS任务互斥，服务关闭会取消两种任务。
- `httpbench_dashboard.go`：验证参数，登录一次，按档位运行，保存不含凭据的报告。
- `httpbench.go`：独立Go HTTP连接池、请求预算和超时、完整读响应/JSON校验、httptrace分段计时、并发安全快照。
- `httpbench_test.go`：只用httptest临时服务验证，不访问实际服务器。

调用顺序：页面POST本机`http/start` → `validateHTTPBench/validateHTTPAccounts` → `executeHTTPBench` → `loginHTTPAccounts`每账号一次、最多4路 → 每档`runHTTPStageTokens`轮询独立token → worker直接GET服务器 → 统计更新 → 状态快照 → 页面GET `http/status` → 引擎保存、页面导出。单账号沿用同流程，原runHTTPStage包装函数保留。

复用本项目已有WS工具的本机控制、认证和统计组织；既有好友查询仍是social API→social RPC→UserRpc.GetUsers批量查询，不改业务协议。本独立性能工具在参考IM项目没有对应面板，不虚称复制其压测实现。正式业务的goctl流程不变，无新中间件。

## 本机启动与操作

Windows PowerShell，仓库根目录：

```powershell
go run ./tools/ws-loadtest -mode dashboard
```

若19090已被旧引擎占用，先在原终端Ctrl+C；后台进程应先核对路径/是否存在运行中的任务，再停止旧工具，不停止正式七个业务服务。启动最新源码后刷新页面。

打开`http://localhost:3000/loadtest`。Vite需已启动并保留现有`/ws-loadtest-control`到127.0.0.1:19090代理。新工具不用更改三组业务API代理；Go自己访问站点。

建议首轮：服务器`https://im.heiyao.icu`，好友列表，档位`1,5,10,20,50`，每档30秒，每档最多20000请求，超时5000ms。填写服务器上已有测试账号和密码，点击开始。接口不创建账号/好友，不发消息；登录调用不计入查询QPS。401停止后续档位，不自动重新登录或重试。不存在凭据的报告可以导出交给他人分析。

最多8档，档位严格递增、并发1..10000、每档1..120秒、每档预算1..200000、单次超时100..30000ms；整个任务受30分钟上限约束。预算先耗尽则该档提前结束。开始/停止在途时忽略旧轮询结果，避免旧任务状态回写；关闭页尽力停止本页启动的任务，进程仍有最终超时。

本地Go引擎必须更新，单独刷新前端不会更新后台EXE。生产上传dist也不会自动部署控制API；此控制端口不得发布到公网。旧浏览器对照页仍可在同源有效登录后使用。

## 指标和解释

每档独立记录`startedAt`（UTC）、并发、状态、发起/完成/成功/取消/在途、实际耗时、QPS、成功率、延迟P50/P95/P99/max、错误分布、HTTP协议分布和复用连接次数。

- QPS=完成请求数/该档实际耗时；完成包括失败，不含取消。成功率=2xx且有效JSON/完成，未断言业务数据语义。
- 总延迟包含连接等待、网络、服务处理、完整响应体读取和JSON有效性检查。响应最大4MiB；超过限制单列失败，不保存响应正文。
- `connectionWait`：GetConn到GotConn，包含连接池等待及新建连接过程，不是纯队列时间。
- `dns`、`tcp`、`tls`：仅在相应事件发生时有样本；连接复用通常无这些样本。无样本显示横线，不伪装0ms。
- `firstByte`：写完请求至首个响应字节，包含网络和服务处理，不等于纯服务器执行时间。
- 分段有重叠、样本集合也不同，不能将各项P95相加得到总P95。多地址连接尝试可能使TCP观察不同于单连接过程。
- `protocols`：实际协商的HTTP/1.1或HTTP/2；启用正常HTTP/2协商，但不保证服务器支持。TLS正常验证，拒绝重定向，Proxy=nil，连接池容量按档位设置，不沿用浏览器6连接限制。
- `HTTP 401/…`、请求超时、网络/读取失败、无效JSON、超大响应分别累计；到时或手动停止取消的在途请求不计服务器失败。
- `completed`表示该档结束，不等于零错误或达到性能标准；需要综合成功率和延迟判断。

引擎保存`tools/ws-loadtest/results/http-<runId>.json`（已在忽略目录），页面导出另外包含手动填写的服务器观测，明确`collectedAutomatically:false`。密码、JWT、登录账号和任意服务端错误正文不写入报告；不要在手动观测里填写敏感信息。Go内存不持久化不等于可保证即时擦除。

## 同时观察服务器

**以下由用户在Linux服务器执行，当前工具没有SSH连接或自动服务器采集能力。**不要把空白数据当0。按每档`startedAt`、`runId`及并发记录服务器和本机资源，确保时钟同步。

### 1. CPU/内存和应用日志

```bash
docker stats user-api user-rpc social-api social-rpc im-api im-rpc im-ws nginx-web mysql
docker logs --since 10m --timestamps social-api
docker logs --since 10m --timestamps social-rpc
docker logs --since 10m --timestamps user-rpc
```

容器名以当前Compose及已知MySQL/Nginx容器为依据。压测机也观察CPU、内存、网络；本机先饱和时测不到服务器上限。报告的每档时间可以对照服务日志，现有日志没有分段耗时就不能凭空补出。

### 2. MySQL只读状态

```bash
docker exec -it mysql mysql -uroot -p
```

在提示中输入密码，不把密码写到命令或报告。进入MySQL后：

```sql
SHOW GLOBAL STATUS WHERE Variable_name IN
('Threads_connected','Threads_running','Connections','Slow_queries','Queries');
SHOW VARIABLES WHERE Variable_name IN
('max_connections','slow_query_log','long_query_time','slow_query_log_file');
SHOW FULL PROCESSLIST;
```

每档前后记录计数差值。`Slow_queries/Queries/Connections`是累计计数，不能把读数直接当每秒值；`Threads_connected`是连接数，不是查询QPS。慢日志若未启用，不能声称已采集慢查询；本任务不远程开启日志或修改数据库全局配置。PROCESSLIST可能包含业务SQL，不直接公开其原始输出。

### 3. Nginx/API/RPC耗时

每个负载GET带`X-Loadtest-Run`和`X-Loadtest-Concurrency`。当前Nginx日志格式不一定含耗时或这些字段；如需关联，可由用户在现有配置`http`块新增以下格式，并在im域名server内增加对应access_log：

```nginx
# http块：
log_format im_perf '$time_iso8601 method=$request_method uri=$uri status=$status '
                   'run=$http_x_loadtest_run concurrency=$http_x_loadtest_concurrency '
                   'request=$request_time connect=$upstream_connect_time '
                   'header=$upstream_header_time upstream=$upstream_response_time';
# im域名server块：
access_log /var/log/nginx/im-perf.log im_perf;
```

不记录Authorization、密码或响应正文。现有`nginx-web`将/data/nginx/log挂载至/var/log/nginx。用户决定修改时，应先备份实际配置，再执行`docker exec nginx-web nginx -t`，检查通过后`docker exec nginx-web nginx -s reload`；本任务没有替用户修改服务器配置。

Nginx request_time是整个请求，upstream_response_time是上游响应观察，并非RPC或SQL各层独立耗时。进一步分层要在API调用RPC前后、RPC执行count/分页SQL/批量昵称RPC前后增加观测或接入链路追踪；当前工具不宣称已采集这些内部数据，也不为了压测改变业务实现。好友链真实代码见`apps/social/rpc/internal/logic/listfriendslogic.go`。

先测出Go直连各档结果：若QPS明显高于浏览器版，原瓶颈主要在客户端路径；若仍接近20，则结合CPU、日志、SQL状态定位，而不是默认加缓存。

## 验证状态

2026-10-20界面修复：确认本机旧引擎HTTP控制接口404，导致开始按钮按连接状态禁用；将按钮容器从不存在的loadtest-actions修为共享loadtest-controls，新增GoHttpLoadTestPage.css统一卡片内边距、区块间距、表头、表单分组、空态与按钮。引擎离线/过旧原因同时显示在开始按钮旁，顶部支持重新连接。已核对旧PID37288空闲且路径匹配后停止，启动新版引擎；直连与Vite代理HTTP状态均正常，本机浏览器只读截图和AX核对确认“本机Go引擎已就绪”且开始按钮可用。未填真实凭据或点击开始压测，未使用Playwright；实际启动PID/日志见当日任务。

本地模拟验证请求预算/并发、直连传输参数、认证头、完整JSON响应、分段计时、复用连接、重定向拒绝、401/超时/取消分类、多档只登录一次、HTTP/WS互斥、陈旧stop拒绝和报告不含凭据。没有真实云压测或服务器资源采集；模拟结果不能作为容量指标。前端类型、控制请求测试和生产构建的实测结果见当日任务。

部署与本机控制限制见[控制服务](../deploy/ws-loadtest-control.md)，原浏览器对照见[浏览器HTTP工具](http-loadtest-page.md)。
