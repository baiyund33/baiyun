# HTTP多账号压测：界面、调用链与学习要点

需要在服务器本机绕过公网时，使用[独立多账号脚本](http-server-multi-loadtest.md)，无需部署本控制引擎或前端。用户后续公网截图已确认100个身份登录与覆盖完成、50并发120秒971.53QPS零失败；该数据不等于新服务器脚本的实测。

更新：2026-10-21。代码及隔离验证完成，真实多账号服务器测试未执行。入口为本机 `http://localhost:3000/loadtest`，不是正式业务站点新增的API。

## 目标与范围

单账号反复查询同页容易持续命中一个缓存键。多账号让每人登录一次、取得各自JWT，然后按请求均匀轮询身份，访问各自的好友/群/会话数据。

**100账号、20并发表示整档最多约20个请求在途，并轮流使用100个身份，不是2000并发，也不等于100人持续在线。** 账号池都预热后仍可能高命中，不能自动称为冷缓存测试。

本次仅扩展工具，不改正式API/proto/数据库、不创建账号或好友、不发送消息、不新增中间件。

## 界面操作步骤

1. 仓库根运行最新版 `go run ./tools/ws-loadtest -mode dashboard`，保持Vite可用。旧引擎占19090时先确认无任务，再手动退出旧引擎；只刷新页面不会更新EXE。
2. 打开 `/loadtest`，选择“多账号 / 独立身份轮询”，填服务器域名和查询接口。
3. 默认预填 `wsbench0001`～`wsbench0100` 共100个账号，可用“恢复默认100账号”重置。也可粘贴每行一个账号、逗号分隔或导入JSON/TXT。文件最多1MB，账号2～10000个，禁止重复；预填不代表自动创建服务器账号。
4. 输入这批账号的统一密码。所有账号必须已存在、密码一致；不会自动注册。
5. 例如100账号、总并发 `1,5,10,20,50`、每档120秒、预算200000、超时5000ms。先确认账号对应服务器及好友数据量，再手动点击开始。
6. 全部登录成功后才进入查询阶段，登录不计入查询QPS。结束后导出JSON，观察账号覆盖、错误、P95/P99及服务器资源。

支持字符串数组，也支持之前WS工具生成的清单：

```json
{
  "accounts": [
    { "id": 101, "phone": "wsbench0000", "passwordEnv": "IGNORED_ON_IMPORT" },
    { "id": 102, "phone": "wsbench0001", "passwordEnv": "IGNORED_ON_IMPORT" }
  ]
}
```

以上仅为格式示例，不代表账号已创建。浏览器只提取字符串phone；passwordEnv等其他字段不提交、不读取本机环境，密码由页面输入。提交后密码清空；账号框保留供复跑，不写localStorage。

只有两个账号可先用两个已有账号验证身份分流；更多账号可复用此前WS准备的清单。仅在线模式准备的账号可能没有好友，配对/集中聊天准备的账号则有关系。新账号空列表与已有好友页的负载不同，必须在观测备注中说明。

多账号支持好友列表、群列表、最近会话。单聊历史暂保留单账号，因为固定好友ID不一定与全部账号都有好友关系，盲测容易产生大量403。

## 文件职责与参考

| 文件 | 职责 |
| --- | --- |
| [GoHttpLoadTestPage.tsx](../../web/src/pages/GoHttpLoadTestPage.tsx) / [样式](../../web/src/pages/GoHttpLoadTestPage.css) | 模式、账号池、导入、统一密码、登录进度、覆盖统计与导出 |
| [httpBenchAccounts.ts](../../web/src/lib/httpBenchAccounts.ts) | 解析列表或WS清单，校验格式/重复，只保留phone |
| [httpbench_dashboard.go](../../tools/ws-loadtest/httpbench_dashboard.go) | 接收请求、重算账号数、先登录再压测、保存脱敏状态 |
| [httpbench_accounts.go](../../tools/ws-loadtest/httpbench_accounts.go) | 账号校验、最多4路登录、用户ID去重、取消和安全错误 |
| [httpbench.go](../../tools/ws-loadtest/httpbench.go) | 轮询token池，保持原总并发/预算，统计覆盖及耗时 |
| [httpbench_multi_test.go](../../tools/ws-loadtest/httpbench_multi_test.go) | 身份分流、预算/401、登录失败/重复身份/取消、报告隐私 |
| [清单测试](../../web/tests/http-bench-accounts.test.cjs) / [组件事件测试](../../web/tests/http-multi-page.test.cjs) | 解析、去重、导入和表单提交/清空密码/旧引擎提示 |

复用当前单账号工具、本机控制安全规则及WS accounts.go的清单/登录方法。已查阅参考 `easy-im-master/go-im/apps/social/rpc/internal/logic/friendlistlogic.go`，其提供好友查询背景但没有对应多账号面板；没有照搬GORM或重建业务服务，正式goctl流程不变。

## 调用顺序与必要处理

```text
页面parseHTTPAccounts → POST本机http/start
  → validateHTTPBench → validateHTTPAccounts
  → 按实际清单重算accountCount，建立30分钟有界任务
  → executeHTTPBench → loginHTTPAccounts
      → 最多4路api.login，每账号一次，保存独立token
      → 全成功且对应不同用户才继续
  → 每档runHTTPStageTokens
      → 以Attempted % token数量分配身份
      → worker总数仍按档位和预算控制
      → 使用该身份GET服务器
  → 状态快照 → 页面展示 → 引擎/页面脱敏报告
```

登录计入整个任务时长，不计入查询QPS。一个登录失败就取消其他登录并停止，不悄悄缩小池继续；多个账号映射同一用户ID也停止。提示仅有账号序号与安全HTTP状态或固定错误分类，不回显账号值、原始响应、密码或JWT。

用户停止/任务超时不进入查询；查询阶段任一401停止该档和后续档位，不自动重新登录。所有账号轮流分配，不把worker固定绑到少数账号，因此低并发也能逐步覆盖整个池。

## 控制接口与报告

本机请求新增 `accountMode: "multi"` 和 `accounts: string[]`，继续使用统一password；不同时提交单个phone。省略mode兼容单账号。请求上限512KiB，仍受Host/Origin/随机控制密钥约束，不允许公网开放。

`http/status.accountModes` 声明single/multi能力。旧引擎没有标记时，多账号开始按钮禁用并提示更新，单账号仍兼容。

| 字段 | 含义 |
| --- | --- |
| settings.accountMode/accountCount | 模式和实际身份池大小，数量由引擎重算 |
| login.total/completed/succeeded/failed/cancelled | 登录进度；未启动的登录不算完成 |
| accountsUsed | 该档至少发起一次请求的不同账号数 |
| accountsCompleted | 该档至少有一次非取消完成结果的不同账号数，包含失败响应 |

界面覆盖按“已发起 / 有完成结果 / 总数”展示，不是成功账号数。预算不足、提前停止会导致覆盖不全；旧报告缺字段则显示无统计，不伪装0。覆盖全部也不代表每人业务正确，须结合错误与业务验收。

报告只含数量和统计，不存账号列表、密码、JWT或原始服务响应；手工服务器观测也不要填写敏感内容。Go内存使用不等于承诺即时擦除。

## 对照与结果边界

- 保持接口、服务器、总并发、时长和预算一致，只改变账号池。
- 记录每人好友/会话量、是否预热；多账号不保证更慢，若全已预热也会高命中。
- 每档冷连接池不等于冷缓存：Redis可跨档变热，不清空公共Redis做测试。
- 同步观察本机/服务器CPU、内存和网络；工具不自动SSH采集遥测。
- 仅检查2xx与有效JSON，不逐字段验证身份隔离或业务内容。缓存写后失效需独立验收。

## 验证与当前运行状态

新增4组Go顶层测试（含子场景）、4项前端解析/组件事件测试，保留原有回归。仓库根执行Go测试、vet及readonly构建；web目录运行Node测试、tsc、Vite构建。全部使用本机模拟服务，不发真实业务负载。

```powershell
go test -mod=readonly ./tools/ws-loadtest -count=1 -timeout=120s
go vet ./tools/ws-loadtest
go build -mod=readonly -o "$env:TEMP/baiyun-http-multi.exe" ./tools/ws-loadtest
```

取消场景首次测试未读取POST body导致模拟服务关闭等待，修正测试后通过，没有因此更改业务取消规则。

后续按钮修复：原组合更新操作曾被自动审批拒绝；用户反馈不能点击后重新核对旧PID38744路径/空闲状态，采用单独停止已确认工具进程、单独隐藏启动新版的操作成功。当前新版PID37136，runtime为TEMP/baiyun-http-multi-20261021，runtime指针已更新；直连及Vite代理HTTP/WS状态均idle，多账号能力single/multi已确认，/loadtest返回200。默认池与按钮原因提示相关6项Node检查、tsc/Vite70模块通过。刷新/重新连接后可用；无需重启生产七后端，没有发起真实多账号压测、浏览器视觉或Playwright检查。

当前限制：已有账号统一密码、均匀轮询、固定接口分页；不支持逐人不同密码、自动注册、不同好友历史目标、流行度权重或固定到达率。后续按真实场景再扩展。

相关：[HTTP工具原理](http-go-loadtest.md) · [控制服务部署](../deploy/ws-loadtest-control.md) · [性能复盘](http-performance-100-to-3000.md)。
