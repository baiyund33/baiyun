# 100个测试用户与已有用户17聊天

更新：2026-10-19。已实现PowerShell入口和Go集中接收模式，模拟测试、vet、构建与脚本参数检查通过；未对真实用户17创建关系或发送消息。

## 目标与范围

原模式为100人分成50对互发。此功能按用户新要求改成另一种拓扑：100个生成的测试账号分别与已有用户17建立双向好友关系，然后向17发送消息，共101个独立用户和101条工具连接。用户17只接收，程序不会代替他发送自动回复。

这既可观察单个接收连接承受并发推送，也能为用户17产生100个独立会话，用于后续前端会话滚动分页人工验收；脚本本身不验证前端渲染或HTTP会话分页。

## 运行

项目根目录PowerShell执行：

```powershell
cd E:\code\baiyun
.\tools\ws-loadtest\chat-with-user.ps1 -UserCount 100 -TargetUserId 17
```

默认持续1分钟，每个测试账号每5秒一条，首条立即发送，计划约1200条。可先用少量账号：

```powershell
.\tools\ws-loadtest\chat-with-user.ps1 -UserCount 10 -TargetUserId 17 -Duration 30s
```

脚本按需提示输入：

1. 用户17的登录手机号；ID17不是登录手机号。
2. 用户17的真实登录密码，安全输入不显示明文。
3. 新测试账号统一使用的专用密码，重复执行需保持一致。

分别保存到当前PowerShell进程环境变量BAIYUN_LOADTEST_TARGET_PHONE、BAIYUN_LOADTEST_TARGET_PASSWORD、BAIYUN_LOADTEST_PASSWORD，子程序继承；不会写进参数、账号文件或报告。已设置的环境变量不重复询问。若登录信息输入错误，更新相应环境变量或在新终端重新运行。不要把真实登录信息写入脚本。

用户17必须已经存在。工具会通过正常登录API取得JWT，并核对返回id=17；不伪造JWT，不为指定ID另造用户，验证失败在生成账号前退出。

可只准备数据或仅运行已有数据：

```powershell
.\tools\ws-loadtest\chat-with-user.ps1 -UserCount 100 -TargetUserId 17 -Mode prepare
.\tools\ws-loadtest\chat-with-user.ps1 -UserCount 100 -TargetUserId 17 -Mode run
```

默认专用账号前缀lt17，生成lt170000至lt170099，清单为tools/ws-loadtest/hub-17-accounts.local.json，不覆盖原配对模式的accounts.local.json。清单不含目标账号凭据。更换目标ID时默认前缀/清单也随之变化；自定义可用-PhonePrefix和-Accounts。

需要Go在PATH中，或传-GoExecutable指定go.exe；默认用户API8888、社交API8889、WS8890、Origin为http://localhost:3000，可分别用-UserApi/-SocialApi/-WebSocketUrl/-Origin覆盖。脚本从自己的位置推导项目根目录，启动Go前切换工作目录，完成后恢复。

## 文件与调用链

| 文件 | 新职责 |
| --- | --- |
| [chat-with-user.ps1](../../tools/ws-loadtest/chat-with-user.ps1) | 100/17默认参数、安全提示密码、隔离清单和前缀、调用Go工具 |
| [main.go](../../tools/ws-loadtest/main.go) | -target-id可选参数；集中模式人数可为任意正数，不再要求偶数 |
| [accounts.go](../../tools/ws-loadtest/accounts.go) | targetLogin验证已有目标；prepare为每个测试账号ensureFriendPair到目标 |
| [load.go](../../tools/ws-loadtest/load.go) | 目标连接先建立并持续读取，所有测试账号peer设为目标ID，目标不启动发送任务 |
| [metrics.go](../../tools/ws-loadtest/metrics.go) | 报告标明hub拓扑、targetUserId和expectedConnections |
| [load_test.go](../../tools/ws-loadtest/load_test.go) | 集中100人/101连接模拟、目标身份不符和原配对模式回归 |

```text
PowerShell入口
  → Go -target-id17 -users100 -modeall
  → 用户17登录，核对ID
  → 注册/登录100测试账号
  → 每人申请17；以17的JWT自动接受；核对双方关系
  → 登录全部账号和17，验证不存在重复身份
  → 先连接17，启动持续读；再连接100发送用户
  → 并发发送：100人 → 17
  → 发送端读确认，17工具连接读实收
  → 关闭101条连接，保存报告
```

好友关系仍通过现有社交HTTP API创建，不直接插入friend表；沿用[基础工具文档](ws-loadtest.md)已核对的申请、接受、单向删除重建及权限规则。参考来源同基础工具：go-im/apps/im/ws/websocket/connection.go、message.go、server.go；没有改变go-zero业务分层或参考ACK协议。

## 学习要点

- 双向好友关系表示双方都能按业务规则聊天，不意味着脚本必须替目标用户自动回复。
- users=100是生成/发送账号数，额外的目标用户连接不计入该数，因此connected和expectedConnections应为101。
- 目标持续读取可让脚本独立核对接收结果；即使17还在浏览器登录，服务端会同时推送到浏览器和工具连接，工具只统计自己的这一条，不把多端广播算成重复消息。
- 目标用户的一条连接会收到100人的推送，正好覆盖服务端Client写锁的集中竞争场景；当前工具客户端每条业务发送连接仍只有一个写任务。
- forwarded不等于实收，接收缺失不直接等于数据库丢失。统计与闭环负载限制沿用基础说明，不将本次模拟结果当作真实容量结论。

## 数据影响与报告

运行all/prepare会通过当前API创建100账号和100对双向关系；原双向表结构通常对应200条好友方向记录。run会写入消息记录，不自动删除或修改用户17的其他资料、原有好友或历史。API连接云数据库时，本机运行脚本也会写入云数据库，需选择实际测试目标。

同一前缀与密码下重跑复用账号/好友；减少发送人数不删除其他清单项。保留原配对模式：直接运行Go工具且不传target-id时行为不变。使用现有目标用户会导致其会话列表/未读界面变化，这是本次指定目标的业务效果。

报告仍在tools/ws-loadtest/results下，新增topology=hub、targetUserId=17、expectedConnections=101；users=100，targetMessagesPerSecond按100发送用户计算。原确认、实收、延迟、超时、重复、断线统计继续适用。

## 实际验证与待办

- Go1.26.7：go test ./tools/ws-loadtest -count=1 -timeout=60s通过，12个顶层测试及2个子测试；新增模拟100测试账号→17的100对好友、101连接、100确认/100实收，重复准备不额外新增账号；错误登录目标ID在创建账号前阻断。
- 原配对模式100客户端、默认all、取消、超时、重复和数据校验回归通过；go vet通过。
- readonly构建baiyun-ws-loadtest-hub-20261019-101414.exe和-help通过。
- PowerShell7.6.5语法解析及模拟Go命令转发通过：核对Users/TargetUserId/Mode、hub独立清单和根工作目录。使用假Go函数捕获参数，没有真正执行注册/压测；首次测试捕获变量作用域不正确，修正测试捕获方式后通过。脚本为带BOM的UTF-8，避免Windows PowerShell读取中文时编码歧义；未独立运行PS5。
- 测试仅使用httptest模拟服务；未登录真实17、创建真实账号/好友或发消息。未使用Playwright，未改后端业务/运行配置/依赖/部署。CGO环境限制，竞态检测仍未执行。

下一步用户运行脚本，核对最终报告和用户17的前端列表；超过20个独立会话后，可在该账号页面验证会话滚动分页及刷新恢复。不要把真实分页验收预先记为完成。
