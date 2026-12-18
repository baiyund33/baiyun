# 本机WS压测控制服务

2026-10-21 P10-24：状态新增setupDiagnosticsSupported，在线报告setupDiagnosticsVersion=1，支持登录/握手失败分类和50条限量样本。确认HTTP/WS均idle后已更新本机引擎PID25980（TEMP/baiyun-ws-diagnostics-20261021）；直连与Vite代理能力true、页面200，无真实负载。仅本机工具更新，无端口、服务器组件或正式服务变更。[诊断说明](../development/ws-setup-diagnostics.md)。

## 在线并发能力更新（2026-10-21）

仅更新本机工具，不修改服务器Compose/端口或七个业务服务。在线模式新增loginConcurrency（默认10，1～100）、connectConcurrency（默认20，1～200）；省略采用默认。状态字段setupConcurrencySupported=true表示支持；旧引擎会在页面阻止在线模式并提示更新，消息模式保持兼容。升级前确认HTTP和WS任务都未运行，再停止旧dashboard、重编译并启动；刷新/重新连接页面。本机本轮已按此流程更新，直连和Vite代理能力均true、页面200，两类负载均未启动。[使用与实现](../development/ws-parallel-setup.md)。

新增在线容量模式：同一页面“压测类型”选择仅在线连接，使用同一Go控制端口。工具修改后需重编译/重启本机引擎（先确认无正在运行任务），正式七业务服务不需重启；实际本机更新与验证记录见当日任务。具体指标见[开发文档](../development/ws-loadtest-page.md)。

2026-10-20：本地开发工具，不部署到服务器。前端使用说明见[WS压测页面](../development/ws-loadtest-page.md)。

## 作用与使用方

浏览器localhost:3000/loadtest/ws经Vite调用本机Go控制服务，它复用tools/ws-loadtest进行独立账号/WS连接压测。控制API不是聊天业务API，不加入根Compose，不对外开放新业务端口。

## 环境与版本

项目根go.mod，Go1.26.7要求；web使用现有Node/Vite。需要服务器用户/社交API、WS及其实际依赖可用。前端已部署到公网也不能直接调用本机服务；此工具支持本机开发站点。

## 文件、端口和凭据

- 工具入口 `go run ./tools/ws-loadtest -mode dashboard`，固定只监听127.0.0.1:19090。
- Vite `/ws-loadtest-control`代理到本机19090；允许页面来源仅http://localhost:3000和http://127.0.0.1:3000。目标WS握手Origin则使用表单的服务器站点，例如https://im.heiyao.icu，二者不是一个概念。
- 启动生成随机控制密钥，前端同源获取后在控制请求头使用；无CORS、外站Origin/Host被拒绝；无密钥不能启动或查看任务。不要在服务器Nginx转发该控制路径，也不要改为0.0.0.0监听。
- 服务器站点/模式/人数等从页面输入。密码仅任务内存使用、不写JSON和全局env；账号清单与报告在tools/ws-loadtest下被Git忽略。

## 启动步骤（Windows PowerShell）

```powershell
cd E:\code\baiyun
go run ./tools/ws-loadtest -mode dashboard
```

另开终端：

```powershell
cd E:\code\baiyun\web
npm run dev
```

打开http://localhost:3000/loadtest/ws。页面显示引擎已连接后手动开始，启动服务本身不发任何业务负载。使用服务器HTTPS站点时验证证书，工具不关闭TLS校验。HTTP API与WS均按输入站点直接连接，不经Vite转发业务负载；Go引擎沿用Proxy=nil设置绕过环境代理。

## 验证

本地控制session和带密钥status应200、状态idle，前端页面应200；不得打印随机密钥或密码。本轮已构建/启动空闲引擎并进行上述只读检查，实际PID和日志见今日任务。没有向业务服务器施压。

点击开始后才有真实账号准备/好友/消息写入，模拟测试不等于服务器容量。指标/条件和手动验收见开发文档。

## 日常操作与排错

2026-10-21后续激活成功：用户反馈按钮不可点，确认原因是旧PID38744未提供multi能力；复核无任务后单独停止旧工具、隐藏启动新版PID37136成功，runtime指针更新，19090直连/Vite代理均确认idle及single/multi。此前组合操作自动审批拒绝为历史阻塞，现已解除。默认池改为wsbench0001～wsbench0100；刷新页面输入统一密码即可开始，尚未代发真实压测。

2026-10-21扩展：HTTP页面增加已有账号池模式、统一密码及独立身份轮询，报告只保留数量和覆盖。控制请求上限512KiB，最多10000账号；最多4路登录、全部成功再查询，HTTP/WS互斥与30分钟上限不变。旧引擎无能力标记时界面禁用多账号并提示更新。新版EXE已构建，但停止旧PID38744的替换操作被自动审批拒绝（blocked by policy），当前未替换；请确认无任务后手动退出旧引擎，仓库根重新 `go run ./tools/ws-loadtest -mode dashboard` 并刷新/重新连接。不修改七后端、Compose、组件或外部端口，详见[多账号开发说明](../development/http-multi-account-loadtest.md)。

2026-10-20扩展：同一引擎新增HTTP直连逐档功能，页面`http://localhost:3000/loadtest`，控制路径`/ws-loadtest-control/http/start/status/stop`，共用本机监听/随机密钥/Host-Origin限制；HTTP和WS任务互斥。Go自己请求服务器，不经过Vite的业务API代理；只登录已有账号及GET查询，不创建测试数据。原浏览器模式移到/loadtest/browser。更新后台引擎后生效，旧EXE会404；不需重启正式七个后端或修改Compose。服务器资源采集未自动实现，参数/指标/只读采集命令见[HTTP直连开发说明](../development/http-go-loadtest.md)。

页面停止只停止本轮任务，不关闭Go控制服务；终端Ctrl+C关闭服务并取消任务，重新启动后前端点击“重新连接”。如果后台启动，先核对进程路径再停止对应PID。端口19090占用时不要重复启动第二个实例；查看原引擎窗口或占用进程。

无法连接引擎：检查19090和Vite是否都启动、是否localhost:3000访问。生产域名访问出现404为预期，未部署控制API。WS握手失败检查服务器AllowedOrigins包含服务器站点以及令牌有效期；不同清单/密码导致登录失败时用原前缀密码，不绕过认证。

整个任务30分钟上限含准备，人数很大时串行登录/准备/100ms建连可能较久，不把等待当死锁。单次计划超过100万消息会拒绝；一次只跑一任务。CPU/内存需要分别在压测机与服务端监控。

## 数据与回退

准备/发送都会影响真实业务库，停止不回滚。账号清单无密码，结果无JWT，分别保留用于复跑和对比；不自动清理服务器测试数据。回退仅停止控制进程或移除页面/开发代理，原CLI仍可使用；不要删除MySQL/Mongo卷。正式业务七服务无需重启。
# 2026-10-21 消息突发场景扩展

新增本地页面`/loadtest/messages`，受相同Host/Origin/随机密钥保护的`/ws-loadtest-control/burst/status|start|stop`，与原HTTP/WS任务互斥。新代码需重新构建/启动引擎。账号密码仅任务内存使用，参数导出和报告不含密码/JWT；不向公网部署19090。

服务器无需部署控制端口，可用Python包装器调用Go `-mode burst -burst-config <JSON> -confirm-write`；与已有CLI共用真实协议，详见[运行手册](../../tools/ws-loadtest/BURST.md)。没有修改正式业务网络、认证或数据库配置。


## 统计V2升级

消息压测运行中改用轻量增量计数，完成后精确计算百分位，并记录独立Go进程CPU/堆/GC/快照耗时。控制接口和业务网络不变；已有本机dashboard需在任务空闲后停止并用最新源码重启。服务器Python会重新构建，使用预编译--engine时需替换最新文件。运行手册[统计V2与原参数复测](../../tools/ws-loadtest/BURST.md)说明上传范围和三个报告文件。此变更不需要修改或重建正式业务容器，不对外开放19090。


## 2026-10-22 消息统计V3升级

仅压测工具与控制页变更，无业务Compose/端口/认证/组件版本变化。burst/status新增kafkaSupported=true，页面据此启用waitFor=accepted及自定义maxInFlight；旧默认stored请求仍可兼容旧引擎，旧报告不伪造受理数。先确认无运行任务，再停止旧dashboard、用原命令go run ./tools/ws-loadtest -mode dashboard重启并刷新页面。此次代理未替用户重启或部署。

受理、最终保存确认、实收及延迟分开，增加在途上限未发计数；受理并非持久化或接收保证。服务器Python默认临时构建新工具，若指定--engine须上传新二进制。配置/真实执行命令与本轮隔离验证见[Kafka消息压测统计V3](../development/kafka-message-loadtest.md)。当前业务Kafka开关未改变，真实验证待用户。
# 2026-10-22 本轮范围核验更新

消息突发工具新增发压前会话边界和范围核验，服务器同步tools/ws-loadtest/burst.go与新增burst_audit.go，Python默认重新构建引擎，不需要重建业务服务；本机看板须重启Go引擎以加载新版。前端两源码与边界含义、严格失败条件和复测命令见[本轮范围核验](../development/message-burst-audit-range.md)。真实服务器新版待验证，不自动改写旧报告。

