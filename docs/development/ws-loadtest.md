# WS单聊压测：准备账号、并发发送与实际接收

更新：2026-10-19。已实现Go工具，模拟验证通过；没有向真实服务注册账号、建立好友或发送压测消息，实际容量仍待用户运行确认。

## 新增集中聊天入口

用户要求100个测试账号都与已有用户17聊天，已新增chat-with-user.ps1和Go -target-id模式；自动准备100对双向好友、共101条工具连接，目标只接收。原配对场景保留；运行命令、密码提示、报告和12项顶层模拟测试结果见[集中聊天说明](ws-loadtest-hub.md)。未对真实账号17操作。

## 目标及参考

用户要求优先压测，并将用户数量提取成变量。使用根模块的Go和已有Gorilla WebSocket，不引入Rust、压测中间件或新的业务服务。默认100个用户、每人一条连接，50对好友双向发送；通过 `-users` 调整。

已阅读参考 `go-im/apps/im/ws/websocket/connection.go`、`message.go`、`server.go` 的连接、消息封装及并发处理。参考使用FrameType/AckSeq等协议，本工具不照搬这些字段，而依据本项目真实的登录接口、`authenticateWS`、`SendMessageRequest`、`ChatMessage`和`SendChatMessage`。工具不是手写替代go-zero服务，不需要goctl生成；业务接口与配置均未修改。

## 文件职责与学习顺序

| 路径 | 职责 |
| --- | --- |
| [main.go](../../tools/ws-loadtest/main.go) | 参数默认值与校验、Ctrl+C、模式分派、报告和退出码 |
| [accounts.go](../../tools/ws-loadtest/accounts.go) | HTTP请求、环境变量密码、账号清单、注册登录及好友准备 |
| [load.go](../../tools/ws-loadtest/load.go) | 登录全部用户、逐个建连接、读写任务、限时发送和在途等待 |
| [metrics.go](../../tools/ws-loadtest/metrics.go) | 锁保护的每条消息记录、确认/实收匹配、重复/错误统计及分位数 |
| [load_test.go](../../tools/ws-loadtest/load_test.go) | 本机临时HTTP/WS模拟服务与关键流程测试 |
| [accounts.example.json](../../tools/ws-loadtest/accounts.example.json) | 使用已有两个账号时的无密码模板 |
| [README.md](../../tools/ws-loadtest/README.md) | 完整运行命令、参数、报告字段和限制 |

## 默认入口：自动完整流程

用户进一步说明没有准备账号和好友，因此默认mode已改为all。IDE运行目录时无需程序参数：入口先prepare注册/登录、申请/接受并核对全部关系，成功后再run。defaultUsers在main.go顶部，默认100；默认前缀loadtest，生成loadtest0000等合成测试账号。环境变量BAIYUN_LOADTEST_PASSWORD仍需在IDE配置，不能把真实密码写进源码。

已有同批次账号可复用；人数降低时保留其他清单项，增回人数后继续复用。准备失败退出，不启动聊天压测。仅准备和仅运行仍分别支持-mode prepare和-mode run，旧的分阶段说明在下方保留；用已有手写账号清单必须选择run以免自动准备误用。

新增默认入口的本地集成测试验证：无mode参数可自动生成4个账号、2对好友并获得4条确认/实收；准备失败没有WS连接；缩小人数不会丢失已有清单。合计10个顶层测试和2个子测试通过，未操作真实服务。

## 两个阶段

### prepare：只准备数据

`prepare → 注册 → 登录拿真实JWT → 保存账号ID/phone → 相邻账号查双向关系 → 申请 → 接受 → 再查双向关系`。

实际HTTP路径：

- POST `/api/user/register`：name、phone、password。
- POST `/api/user/login`：phone、password，响应id/accessToken/accessExpire。
- GET `/api/social/friends?page=1&pageSize=50`：检查自己的好友关系，必要时继续分页。
- POST `/api/social/friend/apply`：toUserId、message。
- GET `/api/social/friend/applications?page=1&pageSize=50`：重复执行遇到已待处理申请时查对应fromUserId/status=0。
- POST `/api/social/friend/applications/:id`：status=1，由接收人JWT接受。

原生HTTP错误可能为纯文本，不把业务失败假定为JSON；本工具只输出HTTP状态，不打印响应中的凭据。重复注册/申请允许在400或409之后尝试登录或找待处理申请，最终必须有正确身份/双向关系，不把所有错误都当成功。网络错误或其他状态直接失败。

当前phone是VARCHAR(20)，注册只要求非空，因此prepare用专用合成标识，如lt10190000；未来增加短信或格式校验时应调整测试数据策略。清单逐个保存，可用相同批次/密码重跑，不自动删除数据。不同密码的已有账号通过各自passwordEnv选择环境变量。

### run：测量聊天链路

```text
读取账号清单（不读业务配置/数据库）
  → 逐个登录，验证独立用户ID与令牌有效期
  → 逐个连接 /ws，子协议[baiyun, JWT]，Origin匹配现有白名单
  → 每条连接启动持续读任务
  → 全部连接成功后开始发送窗口
  → 每个用户发给相邻配对用户
  → 服务端：社交权限RPC → Mongo保存 → 在线推送 → 返回发送确认
  → 接收方读任务确认实际收到；发送方读任务确认处理结果
  → 停止新发送，等在途消息，关闭全部连接，输出报告
```

发送请求仍是 `{"toUserId":目标ID,"content":"loadtest:<批次>:<发送人>:<序号>"}`。发送人由WS鉴权决定，工具不在请求中伪造身份。不需要改proto或新增业务请求ID，第一版用正文里的唯一测试序号关联双方结果。

run只登录和发送，不创建账号/关系。数量不足、重复身份、握手失败或有效期不足会在准备阶段失败，关闭已建立的连接，不降级成少数用户继续并宣称完成目标并发。

## 这次真正需要理解的知识

1. **goroutine**：同一进程里的并发任务。每个客户端一个读任务、一个业务写任务；50对好友可以同时互发。
2. **channel**：任务间通知。每条记录的done在发送方确认或业务失败时关闭，写任务才允许下一条；ctx通知停止发送或取消，客户端done通知断线。
3. **互斥锁**：读任务和发送任务会同时修改统计。measurements.mu保护记录和计数；真实客户端同连接只有一个业务写任务，Gorilla控制帧遵循库允许的并发方式。
4. **持续读取**：不只是接收文字，还让Gorilla处理服务器Ping并回Pong，避免100条空闲连接被误判失联。不能只建连接后睡眠。
5. **闭环负载**：同一连接等确认后再发，避免当前无请求ID协议中的错误归属混淆。服务变慢会降低实际发送量；应同时看目标和实际吞吐，不能只看错误率。
6. **P95延迟**：约95%的已观测样本延迟不高于该值；丢失消息不进入成功延迟样本，所以必须连同missingReceive查看。所有客户端在同一工具进程中计时，不依赖不同服务器时钟同步。

首条消息在全连接完成后立即发送，后续按interval，属于周期性并发突发；ramp控制连接建立，不是平滑发送限速器。超时不自动重发，避免当前没有发送幂等机制时重复入库。

## 成功的含义

- written：测试客户端写WS未报告错误。
- acknowledged：发送人读到合法消息ID与stored/forwarded。
- received：另一条属于目标用户的连接实际读到同一序号、正确双方ID的消息。
- forwarded是服务端的连接写入结果，不能代替received，更不代表用户已读。
- 接收与确认的消息ID不一致、重复、错用户、无效协议、断线、业务错误均记录失败。缺确认/缺接收表示截至统计未观察到，不能直接说数据库丢失。

计划1200条而只写少量消息，即使全收到也不意味着达到20条/秒；报告有plannedMaxMessages/attempted/targetMessagesPerSecond/actualWritesPerSecond，当前未设置吞吐或延迟通过阈值。发送/确认/接收失败的用户停止继续发送；报告不隐藏该错误。

## 运行与验证

执行目录项目根目录；需要已有用户API8888、社交API8889、WS8890及其RPC/数据库依赖，见[WS部署](../deploy/im-websocket.md)、[用户服务部署](../deploy/user-docker.md)及[实际部署索引](../deploy/README.md)。社交API还依赖社交RPC8081。具体命令见[工具说明](../../tools/ws-loadtest/README.md)。不需要浏览器或Playwright。

本轮实际执行：

```powershell
go test ./tools/ws-loadtest -count=1 -timeout=45s -v
go vet ./tools/ws-loadtest
go build -mod=readonly -o <系统临时目录>/baiyun-ws-loadtest-20261019-095133.exe ./tools/ws-loadtest
<系统临时目录>/baiyun-ws-loadtest-20261019-095133.exe -help
```

Go1.26.7，10个顶层测试（另有2个子测试）通过；包括100个模拟客户端各发一条、收到100条确认与100条接收消息、准备重复执行/待处理恢复、forwarded缺实收、确认超时、业务错误、中断、重复身份、重复/归属/ID校验、错误脱敏、重定向阻止和账号清单校验。模拟服务器不访问项目端口、数据库或真实账号。go vet、构建与-help通过。Windows CGO_ENABLED=0且未找到gcc，未执行-race，不声称已完成竞态检测。

未执行prepare/run针对真实服务，未创建100账号、真实好友或消息记录，未重启服务。真实容量、云数据库往返影响、CPU/内存及持续运行稳定性均待用户压测。新工具复用现有依赖，没有修改go.mod/go.sum、应用配置或部署文件；无需新增中间件。

## 下一步

先在专用环境准备账号，再按10→50→100逐级运行并保存报告，同时观察服务资源。两账号也能验证脚本链路，但不是100用户压测。50对各一个会话不能验证单用户超过20条会话的分页；当前前端及P7真实验收待办继续保留。

后续确有需要再补平滑固定速率、吞吐/延迟阈值、资源采样和更多拓扑。脚本目前不覆盖群聊、多实例、可靠离线补齐、浏览器渲染或数据库记录逐条验收。
