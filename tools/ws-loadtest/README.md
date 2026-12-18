# WS聊天压测工具

在线模式现支持登录/握手失败诊断：DNS/TCP/TLS/超时/HTTP状态/协议等分类、系统错误码和最多50条脱敏样本，总数完整统计并随JSON导出；主动取消另计，原始URL/正文/密码/JWT不保存。旧报告不能补回错误，需更新引擎后新测。[说明](../../docs/development/ws-setup-diagnostics.md)。

## 在线建连加速（2026-10-21）

在线模式现支持登录并发10、握手并发20（可配置），固定worker限制在途数量。页面切换在线模式默认全局间隔5ms；CLI需显式 `-login-concurrency 10 -connect-concurrency 20 -ramp 5ms`，CLI原默认间隔100ms保留。已有清单使用run；准备账号和消息模式仍串行。新增阶段耗时、配置/实际并发峰值与取消计数，[完整说明](../../docs/development/ws-parallel-setup.md)。

在服务器本机进行多账号HTTP对照，可使用独立[Python+wrk脚本](../http-loadtest/README.md)，默认100个wsbench账号，不需要启动本工具dashboard。

HTTP面板现支持单/多账号切换：粘贴或导入已有WS清单，使用统一密码逐人登录、轮询各自JWT，保留总并发/预算并展示登录与账号覆盖。不会自动注册或创建好友，旧引擎须更新重启；[使用与限制](../../docs/development/http-multi-account-loadtest.md)。

## 新增：前端控制台

页面现支持“仅在线连接压测”：独立账号登录/保持连接/心跳，显示当前/峰值/结束前在线、握手成功率与P95/P99、登录/握手失败及断线；不创建好友、不发聊天消息。CLI也可追加 `-connections-only`，此时-users允许奇数，-duration表示全部建连尝试结束后的保持时长。all/prepare仅准备账号，run复用清单；其他消息模式不变。

根目录执行 `go run ./tools/ws-loadtest -mode dashboard`，启动本机127.0.0.1:19090控制引擎；本地前端打开 `http://localhost:3000/loadtest/ws`。支持配对/集中发送、all/prepare/run、人数/时长/间隔、真实指标和JSON导出。工具启动不会自动发送负载，点击页面开始才执行；密码在页面输入，不需设置全局环境变量。原CLI仍按下文使用。

完整说明见[WS压测页面](../../docs/development/ws-loadtest-page.md)与[本机控制服务](../../docs/deploy/ws-loadtest-control.md)。只用于本地开发站点，不把控制端口公开。控制台清单与默认CLI清单隔离，勿混用批次。

Go命令行程序，复用根目录go.mod。数量由 `-users` 指定，默认100；原配对模式要求偶数，形成50对好友。另支持全部账号集中发给一个已有目标用户。没有请求数据库的管理权限，也不直接造JWT。

当前已通过本地模拟HTTP/WS测试、go vet和构建，尚未对项目真实服务执行压测。模拟100客户端通过只证明测试程序能完成该流程，不是项目支持100用户的容量结论。



## 100个账号全部与用户17聊天

用户指定的集中聊天场景已提供独立PowerShell入口：

```powershell
.\tools\ws-loadtest\chat-with-user.ps1 -UserCount 100 -TargetUserId 17
```

脚本提示输入用户17的登录手机号、密码和测试账号专用密码，自动注册100账号、申请并接受到17的100对双向好友关系，再向17发送消息。17只接收，不自动替他回复；工具共101条连接用于核对实收。账号清单和前缀与原配对场景隔离，重复运行可复用。

人数通过-UserCount修改；-Mode prepare仅准备，-Mode run仅运行。需要已有用户17的真实登录信息，登录返回ID不匹配时在创建测试账号前停止。默认持续1分钟/间隔5秒，所有实际数据会写到当前API连接的数据库。完整参数、数据影响和验证记录见[集中聊天说明](../../docs/development/ws-loadtest-hub.md)。

## 原配对模式：IDE直接运行，自动准备再压测

不需要手动创建100个账号和50对好友。默认模式已改为all：

```text
自动注册/复用100个测试账号
  → 自动登录
  → 自动发送好友申请并接受，核对50对双向好友
  → 建立100条WS连接
  → 执行聊天压测并保存报告
```

在GoLand现有的目录运行配置中，Directory选择 `E:/code/baiyun/tools/ws-loadtest`，Working directory选择 `E:/code/baiyun`，Program arguments可以留空；Environment添加 `BAIYUN_LOADTEST_PASSWORD`，值填专用测试密码。密码只配置一次，之后点击Run。仍需后端服务及实际依赖已启动。

人数直接改main.go顶部的 `defaultUsers = 100`，或在Program arguments中用 `-users 10` 覆盖。默认账号标识为loadtest0000至loadtest0099，默认50对好友。修改人数为10时准备/压测前10项，已有清单里的其他账号仍保留；以后增回100可复用。相同前缀与密码下重复执行会复用账号，不每次新增一批。不同前缀的旧清单会拒绝覆盖，需选择相应phone-prefix或新accounts路径。

准备失败立即停止，不会继续压测。若只想创建账号/好友，在Program arguments填写 `-mode prepare`；只想使用已有账号测量则填 `-mode run`。下面保留PowerShell的分阶段方式，两种方式任选即可。

## 可选：分阶段准备100个专用账号

Windows PowerShell，工作目录 `E:/code/baiyun`。需要已有用户API8888、社交API8889、WS8890及其实际RPC/数据库依赖。配置地址指向哪里，注册、好友和消息数据就写到哪里；建议使用专用测试环境。当前运行配置可能连接云数据库，启动本机API不代表数据也在本机。

```powershell
cd E:\code\baiyun

# 只改这里即可调整用户数，例如10、50、100。
$UserCount = 100

# 密码不放入文件或命令行参数；同一批测试账号使用专用密码。
$testPassword = Read-Host "输入专用测试密码" -AsSecureString
$env:BAIYUN_LOADTEST_PASSWORD = [System.Net.NetworkCredential]::new('', $testPassword).Password

go run ./tools/ws-loadtest -mode prepare -users $UserCount -phone-prefix lt1019
```

prepare依次通过注册/登录接口准备账号，保存 `tools/ws-loadtest/accounts.local.json`；随后相邻账号申请、接受并核对双向好友关系。准备阶段不计入消息延迟。

- 示例生成 `lt10190000`、`lt10190001` 等测试账号。当前注册只要求phone非空且数据库长度不超过20，因此可使用合成标识；不是实际手机号，不发送短信。未来若加入严格手机号/SMS验证，需要相应测试数据方案，不能关闭真实校验来压测。
- 前缀1至16位，限定英文字母、数字和下划线。不同批次应使用不同前缀及 `-accounts` 路径；已有清单前缀不符会拒绝覆盖。
- 相同前缀和密码可重新prepare，人数可增减；已注册账号必须能用本次密码登录，已建立的双向好友会跳过，已有待处理申请会查找并接受。
- 每准备完一个账号就保存一次清单，中断后重跑同一命令恢复。清单只包含phone、id和可选密码环境变量名，JWT只在内存中。
- 不自动清理账号、好友或Mongo消息，不重置现有数据库。删除用户接口不代表消息会级联删除，清理需按独立测试环境的数据方案处理。

## 执行压测

沿用上面终端中的密码环境变量：

```powershell
go run ./tools/ws-loadtest -mode run -users $UserCount -duration 1m -interval 5s
```

建议先用同一批清单的前10人运行，逐步增加：

```powershell
go run ./tools/ws-loadtest -mode run -users 10 -duration 30s -interval 5s
go run ./tools/ws-loadtest -mode run -users 50 -duration 1m -interval 5s
go run ./tools/ws-loadtest -mode run -users $UserCount -duration 1m -interval 5s
```

清单至少有users个账号，使用前users项；不同账号必须登录为不同用户。每人1条连接，不把同一账号的100条连接当成100人。run不会注册账号或新增好友；关系缺失时会记录业务错误并失败。

连接逐个建立，默认间隔100ms；全部建立成功后统一开始发送。每人立即发首条，之后按interval发送，因此会产生周期性并发突发，而非严格均匀的固定RPS。100人、1分钟、5秒间隔，计划最多约1200条消息，目标持续速率20条/秒。

同一连接最多一条等待确认；超时、写失败或业务错误后停止该用户发送，不自动重连/重发。该闭环模型在处理变慢时会主动降低实际发送速率，不能单凭没有错误宣称系统达到目标吞吐。报告中同时提供目标速率、实际写入速率、尝试数和计划最大数。

结束发送后继续读取在途消息，默认最长10秒；Ctrl+C取消并尽力写出中断报告。每条连接只有一个业务写任务和一个持续读任务，读任务同时处理服务器Ping/Pong。

## 使用已有两个账号

```powershell
Copy-Item tools/ws-loadtest/accounts.example.json tools/ws-loadtest/accounts.local.json
```

编辑local清单，将phone替换为你的两个测试账号，不把密码写入JSON。示例分别使用 `BAIYUN_TEST_A_PASSWORD`、`BAIYUN_TEST_B_PASSWORD`，在终端以同样的安全输入方式设置这两个环境变量。两个账号须已互为好友，然后运行：

```powershell
go run ./tools/ws-loadtest -mode run -users 2 -duration 30s -interval 5s
```

若两账号使用相同测试密码，也可移除各项passwordEnv，统一读取 `BAIYUN_LOADTEST_PASSWORD`。本地清单与results目录已被本目录.gitignore排除；不要提交其他命名的真实账号文件。

## 参数

| 参数 | 默认值 | 含义 |
| --- | --- | --- |
| `-users` | 100 | 生成/发送账号数；配对为2至10000偶数，集中模式为1至10000 |
| `-target-id` | 0 | 0为配对；正数为已有目标用户ID，凭据用TARGET环境变量提供 |
| `-mode` | all | all自动准备并压测；prepare仅准备；run仅压测 |
| `-accounts` | tools/ws-loadtest/accounts.local.json | 账号清单 |
| `-phone-prefix` | loadtest | 自动准备的专用账号前缀 |
| `-duration` | 1m | 全连接成功后的发送窗口 |
| `-interval` | 5s | 每位用户的发送间隔 |
| `-ramp` | 100ms | 相邻连接建立间隔 |
| `-timeout` | 10s | HTTP、握手、写入及发送确认超时 |
| `-drain` | 10s | 发完后等接收方消息的最长时间 |
| `-user-api` | http://localhost:8888 | 用户API根地址 |
| `-social-api` | http://localhost:8889 | 社交API根地址 |
| `-ws` | ws://localhost:8890/ws | WS入口 |
| `-origin` | http://localhost:3000 | 必须符合现有WS白名单 |
| `-report` | results下唯一批次文件 | JSON结果路径，相对路径从执行目录解析 |

查看完整帮助：`go run ./tools/ws-loadtest -help`。工具直连目标服务，不使用系统代理、不跳过TLS校验、不跟随HTTP重定向。单次计划消息不得超过100万，避免压测端无界保存统计记录；这不是服务容量限制。

## 如何看报告

默认位于 `tools/ws-loadtest/results/<批次>.json`，终端显示路径和摘要。退出码0为通过，1为准备/测试/报告写入失败，2为参数或账号清单错误。

| 字段 | 含义 |
| --- | --- |
| status | passed / failed / setup_failed / interrupted |
| topology / targetUserId | pairs或hub；集中模式下的目标用户ID |
| connected / expectedConnections | 实际/预期连接数；集中模式比users多1条目标接收连接，部分失败不继续压测 |
| plannedMaxMessages / attempted | 理论计划最大数量 / 实际尝试数量 |
| targetMessagesPerSecond / actualWritesPerSecond | 目标速率 / 实际写入数除以发送窗口秒数 |
| written | 客户端写WS未报错的消息数，不代表接收方收到 |
| acknowledged | 发送方读到有效消息ID及stored/forwarded确认 |
| received | 接收方读到相同测试序号且双方ID匹配的消息数 |
| missingAck / missingReceive | 已写成功、截至统计仍缺确认/缺接收的数量，不直接等于数据库丢失 |
| forwarded / stored | 发送方收到的两种保存/转发状态计数 |
| ackLatency / receiveLatency | 从本程序开始本条写入到确认/接收的延迟，含样本数、P50/P95/P99/最大值，单位毫秒 |
| writeErrors / ackTimeouts | 本地写失败 / 等待发送确认超时 |
| businessErrors / invalidFrames | 服务返回业务错误 / 格式、身份、未知序号或协议不符 |
| duplicateAck / duplicateReceive / idMismatches | 重复确认/重复实收/发送方和接收方消息ID不一致 |
| unexpectedDisconnects | 工具主动结束之前的读取连接失败 |
| sendWindowSeconds / elapsedSeconds | 发送窗口 / 含登录、握手、等待和关闭的总耗时 |

通过条件是全部连接成功、至少有成功写入、没有上述缺失/错误/重复/断线；不包含P95阈值或最低吞吐门槛。ID和正文序号用于核对，不模拟已读。服务器forwarded并不保证接收方已经读到；工具必须观察到接收方真实WS帧才计received。

本工具不检查Mongo真实记录数量、不自动监控CPU/内存、不验证浏览器UI、不测试注册/登录峰值、群聊、多实例或可靠重试。它会通过正常业务链写入聊天记录，100人分50对也不等于一个用户拥有20个以上会话，不能代替会话列表多页验收。运行时可另用任务管理器或服务器 `docker stats` 观察资源，记录压测端与服务端是否同机。

## 本地验证与学习

HTTP直连压测也使用`go run ./tools/ws-loadtest -mode dashboard`，本机打开`http://localhost:3000/loadtest`。新`httpbench*.go`直接GET服务器并逐档统计QPS/延迟/连接与首字节耗时，HTTP和WS任务互斥。只登录已有账号，不创建测试数据；服务器资源另行采集。[详细说明与采集命令](../../docs/development/http-go-loadtest.md)。旧浏览器页面为/loadtest/browser，原WS CLI不变。

报告新增`disconnectDetails`：UTC断线时间、用户ID、WS关闭码、错误分类与安全摘要，最多100条；`disconnectDetailsOmitted`记录超出条数，异常总数仍完整。在线/消息模式均支持，正常主动清理不记异常。1006为本地异常关闭观察值，0代表未取得关闭码，不可据此认定故障责任端。任意原始错误/关闭文本不导出，防止包含凭据；当前服务固定原因“连接超时”可保留。页面增加明细表，旧报告不能恢复未记录的原因，需更新引擎后重新测试。

```powershell
go test ./tools/ws-loadtest -count=1 -timeout=45s -v
go vet ./tools/ws-loadtest
go build -mod=readonly -o "$env:TEMP/baiyun-ws-loadtest.exe" ./tools/ws-loadtest
```

测试仅启动httptest临时HTTP/WS服务器：包括默认all入口自动准备至收发、降低人数保留清单、准备失败阻止建连，以及准备/重复执行/待处理申请恢复、100个模拟用户互发、forwarded无实收、确认超时、业务错误、中断、重复身份、归属/重复/ID校验、错误脱敏和重定向阻止。没有访问当前运行的服务或真实数据库。当前Windows环境CGO_ENABLED=0且未发现gcc，未执行race检查，不能据此声称无数据竞争。

先读main.go理解参数，再读accounts.go理解准备，再读load.go中的runLoad/sendMessages/readMessages，最后读metrics.go理解统计。详细设计、真实接口映射和知识点见[开发文档](../../docs/development/ws-loadtest.md)。
# 突发消息与数据库写入压力场景

新增独立前端`http://localhost:3000/loadtest/messages`及服务器`server_burst.py`，支持基线/突发/停发恢复/持续阶段、双端核验、晚确认、历史分页及只读采样。它与下方原在线/消息场景并存，不修改原命令默认行为。完整步骤见[BURST.md](BURST.md)及[开发说明](../../docs/development/message-burst-loadtest.md)。


消息突发统计V2：运行中增量计数、结束后锁外精确排序，附发压CPU/内存/GC诊断；服务器包装器导出generator.jsonl。原参数重测和版本确认见[BURST.md](BURST.md)。


### 2026-10-22 Kafka消息协议兼容

共享测量引擎已识别chat_publish_result并独立统计受理/未知/受理延迟，普通WS模式仍等待最终保存后继续，原acknowledged不是入队数。突发模式新增可选受理等待与全局在途上限、阶段/CLI/控制页V3；见[BURST.md](BURST.md)及[开发说明](../../docs/development/kafka-message-loadtest.md)。Kafka重放按同ID唯一计数，不代表数据库重复写入；真实历史核验和最终保存/实收缺口仍决定完整性。未执行真实Kafka负载或变更正式服务。

## Linux后台持续模拟聊天

入口 `simulate-chat.sh start/stop/status/logs`，常用环境变量在文件顶部，密码交互输入。默认100人、每人1秒，不设总时长；内部每3分钟生成报告并重新建连续跑，错误则停止。新版包直接解压至/data/sh后 `./simulate-chat.sh start`，结束用 `./simulate-chat.sh stop`。无需nohup或重部署。见[说明](../../docs/development/simulate-chat.md)。Linux后台信号与真实业务待服务器验证。
