# WS在线压测：登录与握手失败诊断

2026-10-21，P10-24：用户明确要求完善诊断后实现。定位背景为6000在线测试：5990次握手中4057成功、1933失败，Nginx对应4057个101和1个499，WS shedding drop为0；旧工具只保留失败计数，无法解释失败原因。本次完善独立压测工具，不调整服务器限制、登录鉴权或WS业务协议。

## 使用方式

刷新本机 `/loadtest/ws`，选择仅在线模式、复用已有清单。保持此前登录10/握手20/间隔5ms/超时10000ms等参数做对照，不同时改变其他变量。运行后查看“登录与握手失败诊断”，或导出JSON。旧报告没有保存的错误无法恢复，需要新任务重新采集；重启引擎前完成的报告仍在 `tools/ws-loadtest/results/`。

只支持在线模式 `runConnections` 的登录和握手诊断；账号准备和消息模式没有新增此明细。公共HTTP调用保留内部错误链，但对外错误文本继续使用固定脱敏说明。异常断线仍使用既有断线明细，与建立连接前失败分别统计。

## 报告字段

| 字段 | 作用 |
| --- | --- |
| setupDiagnosticsVersion | 本次实现为1；旧报告缺字段不能解释成零错误 |
| setupFailureCounts | 按请求阶段/最后观察位置/分类/HTTP状态统计全部失败 |
| setupFailures | 本轮最先完成的最多50条失败样本，非每个分类各50条 |
| setupFailuresOmitted | 超过样本上限的条数，不影响完整分类计数 |

样本包括UTC时间、login/handshake、原清单中从1开始的accountIndex、已知userId、category、phase、HTTP状态（收到时）、底层系统socket错误码（存在时）、耗时和固定说明。登录失败后成功身份会压缩为握手列表，但样本仍保留原清单序号。并发完成的样本按记录顺序排列，不承诺按账号排序。

示例是结构示意，不是本项目实测错误：

```json
{
  "setupDiagnosticsVersion": 1,
  "setupFailureCounts": {"handshake/http_upgrade/http/HTTP_503": 1},
  "setupFailures": [{
    "at": "2026-10-21T05:00:00Z", "stage": "handshake", "accountIndex": 7,
    "category": "http", "phase": "http_upgrade", "httpStatus": 503,
    "durationMs": 123.4, "message": "收到HTTP响应，状态不符合预期；请对照服务日志"
  }],
  "setupFailuresOmitted": 0
}
```

## 怎样解释分类

- dns：域名解析错误；tcp：TCP建立失败；socket：其他底层socket错误，可对照系统错误码。
- tls：已识别的TLS协议/证书错误。无法识别的错误保留unknown，不根据错误文本猜测。
- timeout：超时，同时查看phase。登录HTTP使用httptrace观察获取连接、DNS、TCP、TLS、等待HTTP响应；这不是每阶段精确计时。
- 在线WSS握手TCP连接建立后只知道进入 `tls_or_http_upgrade`，不能仅凭超时断言是TLS或服务器HTTP升级处理慢；普通WS对应 `http_upgrade`。
- http：收到不符合预期的HTTP状态。握手即使收到200也不是正常升级；正常需要101和应用子协议baiyun。
- eof：对端提前关闭；protocol：升级/子协议校验失败；response：登录响应读取/JSON失败；identity：登录身份或有效期不符合清单；credentials：本地测试凭据无效。
- unknown：证据不足。分类只能缩小调查方向，不自动证明服务端、压测端或中间网络的根因。

主动停止的在途登录/握手沿用取消计数，不混入普通失败诊断。重复用户ID、令牌预算不足等全任务校验错误仍在任务error显示，不伪装成网络握手错误。

## 实现与文件

1. `tools/ws-loadtest/accounts.go`：HTTP调用增加httptrace及带Unwrap的固定说明错误；HTTP状态沿用httpFailure，登录JSON与身份失败提供明确类型。
2. `tools/ws-loadtest/setup_diagnostics.go`：使用errors.As/Is识别错误链，只输出白名单字段；不保存err.Error、响应正文、URL、请求头、密码或JWT。
3. `tools/ws-loadtest/connections.go`：持原有互斥锁更新计数与样本；快照复制切片和map，避免轮询读取与worker写入竞争。
4. `tools/ws-loadtest/metrics.go`、`dashboard.go`：扩展报告与setupDiagnosticsSupported能力字段；JSON导出沿用原结果写入流程。
5. `web/src/api/wsLoadtest.ts`、`web/src/components/SetupDiagnostics.tsx`、`web/src/pages/WsLoadTestPage.tsx`：展示分类/样本/省略数、旧报告提示、React文本转义。

参考来源是当前工具的accounts/connections/metrics及既有异常断线诊断流程，参考项目没有本次压测控制台诊断可直接复用。本次没有修改go-zero正式服务骨架或参考仓库。并发与资源清理知识见[并发建连](ws-parallel-setup.md)。

## 验证与限制

Go新增4个顶层测试（含分类及HTTP模拟子场景）：HTTP401/429/503、200错误升级分类、DNS/TCP/TLS类型、超时/取消、EOF/未知、错误链保留、敏感信息不入报告、50条样本上限与73条完整计数、部分登录失败后原清单序号。前端新增2项测试覆盖诊断展示/HTML转义、旧报告与空态。

实际通过 `go test -mod=readonly ./tools/ws-loadtest -count=1 -timeout=120s`、`go vet ./tools/ws-loadtest`、readonly构建；全部50项Node测试通过，最终小幅UI变更后4项相关测试再次通过；tsc、Vite71模块构建通过。未做真实6000在线复测、浏览器视觉或race检测。不自动输出每条失败日志，避免再次制造大量日志。

本机引擎运行与升级方法见[控制服务部署](../deploy/ws-loadtest-control.md)。只有新报告能解释下一轮具体失败，不能用模拟结果替代真实网络诊断。


## 诊断区域布局调整（P10-25）

登录诊断与异常断线现在使用独立留白、数量徽标、浅色空状态，长统计/关闭码说明默认折叠；有明细时表格滚动并固定表头，窄屏保留横向滚动。无错误不等同容量验收通过；数据与压测流程未改变。相关4项前端测试、tsc和生产构建通过，浏览器视觉待用户刷新确认。
