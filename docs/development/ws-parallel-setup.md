# WS在线压测：并发登录与建连

2026-10-21：已实现并通过本地模拟验证；本机引擎已更新。没有代跑6000或10000条真实连接。

## 为什么以前慢

旧在线模式先逐个登录，再逐个握手，每次握手后等待间隔。6000个账号、100ms间隔，单是间隔就接近600秒，另外还有全部登录和网络握手时间。降低间隔无法消除串行请求的等待。

现在把登录和握手各自交给固定数量的worker（处理任务的goroutine）。同一阶段允许多个请求等待网络，但有并发上限，避免一下启动6000个登录或握手请求。两个阶段仍按“全部登录结束→全部握手结束→保持在线”执行。

## 页面操作和参数

刷新 `http://localhost:3000/loadtest/ws`，选择“仅在线连接压测”，已有账号清单选择“复用已有清单，只压测”。目前本地已确认清单有6442项，可以选6000；不能直接选10000复用。

| 参数 | 建议起点 | 含义 |
| --- | --- | --- |
| 在线用户数 | 6000 | 独立账号数量，不是瞬时握手并发 |
| 登录并发 | 10 | 同时等待登录的请求上限，允许1～100 |
| 握手并发 | 20 | 同时进行WS握手的上限，允许1～200 |
| 全局建连发起间隔 | 5ms | 整个握手阶段统一限速，最多约200次发起/秒 |
| 保持在线 | 30～60秒 | 全部握手尝试完成后才开始计时 |
| 登录/握手超时 | 10000ms | 单次请求超时，不是全任务超时 |

5ms间隔下，6000次派发本身至少约30秒，实际还需要登录和握手时间，不能保证总时间。0ms表示取消发起间隔，仍受握手并发限制。先观察失败率和服务器资源，再提高并发。

账号准备 `prepare/all` 中的注册和清单保存仍逐账号执行；本次只加速在线测试的登录与握手。已有清单用 `run` 可避免重复准备。消息压测模式的建连流程没有改变。

## 命令行

在项目根目录执行，先按原工具说明安全提供 `BAIYUN_LOADTEST_PASSWORD`。下面的 `<已有清单路径>` 必须换成实际清单路径，不能把占位值原样运行：

```text
go run ./tools/ws-loadtest -mode run -connections-only -users 6000 -accounts <已有清单路径> -user-api https://im.heiyao.icu -ws wss://im.heiyao.icu/ws -origin https://im.heiyao.icu -login-concurrency 10 -connect-concurrency 20 -ramp 5ms -duration 60s -timeout 10s
```

CLI的默认ramp仍为100ms，需显式调整；页面切换到在线模式默认5ms。密码、JWT不加入报告或命令参数。控制服务启动方式和安全边界见[本机控制服务](../deploy/ws-loadtest-control.md)。

## 文件与调用流程

- `web/src/pages/WsLoadTestPage.tsx`：在线模式参数、能力检测与指标展示；旧引擎不支持时明确提示更新。
- `web/src/api/wsLoadtest.ts`：控制请求和报告类型。
- `tools/ws-loadtest/dashboard.go`：参数转为CLI选项；未传并发使用10/20，状态声明 `setupConcurrencySupported`。
- `tools/ws-loadtest/main.go`：两个并发选项和范围校验。
- `tools/ws-loadtest/setup_workers.go`：固定worker、无缓冲派发通道、全局间隔、取消后等待任务退出。
- `tools/ws-loadtest/connections.go`：并发登录→拒绝重复用户ID→并发握手→令牌有效期检查→保持→清理。
- `tools/ws-loadtest/metrics.go`：报告字段。

登录结果写入原索引位置，最后按原顺序筛选成功账号；用互斥锁保护计数、用户ID集合和连接列表。进度按完成数递增，不用乱序完成的账号索引。普通登录/握手失败保留到最终失败报告，重复身份等致命错误停止派发。

停止时取消在途请求，握手TCP已建立也主动关闭以退出等待。所有worker退出后再清理成功连接，避免并发追加与清理冲突；清理最多64路，全部共享200ms控制帧截止时间，然后关闭连接并等待读取goroutine退出。正常结束主动关闭不算异常断线。

## 新指标与结果解读

| JSON字段 | 含义 |
| --- | --- |
| loginConcurrency / connectConcurrency | 本轮配置的登录/握手并发上限 |
| peakLoginInFlight / peakHandshakeInFlight | 实际同时在途的峰值，可能小于配置 |
| loginAttempts / loginSucceeded / cancelledLogins | 登录尝试、成功、取消数量；取消不计普通登录失败 |
| loginSeconds | 整个登录阶段耗时 |
| connectionSetupSeconds | 握手阶段耗时，包含全局间隔 |
| rampMs | 本轮全局发起间隔 |

握手P95/P99是单次握手耗时，不包含账号准备/登录，也不等于全部建连时间。原 `holdSeconds` 单独记录保持时长。旧报告缺失新字段显示“—”，不能假设旧测试并发为0。

## 参考与验证

沿用项目现有 `connections.go`、`load.go` 和 `accounts.go` 的认证、心跳与报告约定。参考背景文件为 `easy-im-master/go-im/apps/im/ws/websocket/connection.go`，该文件用于理解连接与资源清理；本次worker调度为工具自身实现，没有照搬参考业务服务，也未调整go-zero服务骨架或业务协议。

实际通过：

```text
go test -mod=readonly ./tools/ws-loadtest -count=1 -timeout=120s
go vet ./tools/ws-loadtest
go build -mod=readonly -o <临时目录>/ws-loadtest.exe ./tools/ws-loadtest
node --test web/tests/*.test.cjs
tsc
vite build
```

Windows实际Node测试由PowerShell枚举测试文件后传入，48项通过；Go新增模拟覆盖实际重叠与上限、重复身份、登录/握手取消、全局间隔、失败停止和配置能力。前端新增2项验证默认参数/提交和旧引擎阻止在线模式。构建70模块通过；未做真实6000连接、浏览器视觉验收或race检测。

本机确认HTTP/WS均空闲后替换引擎，新PID17512；直连19090与Vite代理均返回能力true、页面200，两类任务仍未运行。本次提升的是压测端建立负载的速度，不代表服务器吞吐提升。此前“保存账号清单失败”的底层原因仍未查明，本次没有将其标为修复。
