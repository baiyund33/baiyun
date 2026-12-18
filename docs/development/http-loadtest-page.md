# 浏览器HTTP QPS压测页面

2026-10-20更新：默认/loadtest已切换为[Go直连逐档压测](http-go-loadtest.md)，本文旧浏览器模式移至/loadtest/browser，仅用作同源浏览器路径对照。

2026-10-20：用户授权新增压测前端、开始按钮与重要指标。已实现浏览器直接发起的HTTP只读压测，不是静态模拟看板，也不是服务器侧压测调度器。没有新增业务API或外部中间件；第一版业务部署/验收完成状态保持，本文是后续工具开发。

## 目标、范围与参考

打开同源 `/loadtest/browser` 页面，选择接口，设置并发/时长/请求上限/超时，然后点击开始。复用已登录账号的JWT，对实际接口发GET请求并显示实时指标，可停止和导出结果。仅测当前账号、当前查询参数和数据量，不代表多用户工作负载或服务器极限。

参考当前 `tools/ws-loadtest/main.go` 的数量/时长/取消控制和 `metrics.go` 的延迟/失败统计区分，并沿用React前端结构；HTTP测试不照搬WS确认/实收概念。此前已读参考项目 `web-im/src/components/index.vue` 的联系人/消息布局，但本独立工具页没有对应的参考项目性能面板，不声称照搬其实现。该工具不属于正式业务服务，无需为纯浏览器发请求另建.proto/.api服务。

## 打开方式

1. 在同一浏览器、同一站点登录白云。
2. 主导航柱状图当前打开/loadtest的Go工具，再点“浏览器对照测试”进入 `/loadtest/browser`；也可直接输入该路径。
3. 本地：`http://localhost:3000/loadtest/browser`；生产：`https://im.heiyao.icu/loadtest/browser`。
4. 如果还没有登录，开始时给出登录提示；运行时401会停止测试。

不同协议/域名/端口的localStorage不互通，不能用localhost登录去复用生产站点身份。不在报告或日志保存JWT，不自动注册账号、建立好友或写聊天消息。

## 控制参数与接口

| 参数 | 默认 | 限制/含义 |
| --- | --- | --- |
| 接口 | 好友列表 | 明确只读路径白名单，不支持任意URL |
| 并发请求 | 5 | 正的安全整数，不设30上限；每任务最多一条在途请求，任务数不超过本轮请求预算 |
| 时长 | 15秒 | 1..120秒；到时中止在途请求 |
| 请求上限 | 1000 | 1..20000次；总发起达到上限后等待在途完成 |
| 单请求超时 | 5000ms | 100..10000ms，超时归失败 |

达到时长或请求上限任意一个条件就结束，因此实际耗时可以短于配置时长。手动停止、关闭工具页会取消在途请求与后续发送，不自动重试或自动继续下一轮。

可选接口：

- `/api/social/friends?page=1&pageSize=20`
- `/api/social/groups?limit=20`
- `/api/im/conversations?limit=20`
- `/api/im/messages/<好友用户ID>?limit=20`

浏览器请求同源路径，实际后端由开发Vite或生产Nginx代理决定。固定GET、禁用浏览器缓存、不允许重定向，携带当前账号Bearer token。历史查询需要真实好友用户ID，填入无权限ID会如实统计失败。空列表虽然可能返回200，但不等同大量历史数据的负载，应在报告旁记录测试数据规模。

### localhost页面压测服务器（2026-10-20）

用户授权后，web/vite.config.ts中的/api/user、/api/social、/api/im三组target均已改为https://im.heiyao.icu，保留changeOrigin:true和原请求路径。流程是本地浏览器→本机Vite→服务器Nginx→服务器API/RPC；不需要浏览器跨域请求或放宽服务器CORS。结果仍包含本地网络与代理耗时。

在localhost:3000主页退出旧会话并重新登录，再打开localhost:3000/loadtest/browser；必须使用服务器中有效的账号。此变更也会使本地聊天主页的所有HTTP操作访问服务器，注册/修改等操作由使用者主动执行时影响服务器数据。/ws代理仍是原本机8890，本轮只切换HTTP压测，不把本地聊天页WS状态当服务器WS测试。

Vite通常在配置变更后自动重启；若未生效，在web目录重新执行npm run dev。无需重建服务器镜像或重新发布dist，因为server.proxy仅在开发环境生效。本次只加载核对配置，未登录服务器或实际压测。

## 指标定义

| 指标 | 计算和适用范围 |
| --- | --- |
| 已发起 | 实际调用fetch次数，不是计划次数 |
| 已完成 | 得到成功或失败结果；停止/到时取消单列 |
| 成功 | HTTP 2xx且Content-Type为JSON、完整响应体可解析 |
| 失败 | 非2xx、超时、网络错误、非JSON或解析失败 |
| 完成QPS | 已完成 / 本轮实际经过秒数，含失败 |
| 成功QPS | 成功 / 本轮实际经过秒数 |
| 成功率 | 成功 / 已完成 × 100%；无样本显示横线 |
| 平均、P50/P95/P99、最大延迟 | 从fetch前到完整响应读取/解析后，包含成功与失败样本，不含取消 |
| 趋势 | 按完成时间分桶的每秒完成次数；首尾桶可能不足一秒 |
| 在途/取消 | 尚未完成数量、因停止/时长/身份失效取消数量，不将取消伪装为服务器失败 |

P95表示95%的已完成样本耗时不超过该值，P99关注尾部慢请求。采用排序后nearest-rank百分位；样本少时P95/P99可能都等于最大值。平均QPS与某一秒的峰值不同，不混用。

这是固定并发的闭环模型：请求变慢时，每个任务发送下一条也更慢，实际负载会降低；没有固定目标RPS或开放模型，不应把“无报错”解释为某目标QPS已达标。HTTP成功率也不包含返回业务字段正确性断言，需另做功能测试。

## 文件职责与调用流程

| 文件 | 职责 |
| --- | --- |
| `web/src/App.tsx` | `/loadtest/browser`独立页面入口，原聊天入口不变 |
| `web/src/components/DesktopWorkspace.tsx` | 柱状图工具按钮，以新窗口打开 |
| `web/src/pages/LoadTestPage.tsx` | 参数、按钮、状态、指标、SVG趋势及JSON下载 |
| `web/src/pages/LoadTestPage.css` | 桌面/窄窗口工具看板样式 |
| `web/src/lib/httpLoadTest.ts` | 参数白名单、并发任务、超时/停止、计数和延迟统计 |
| `web/tests/http-loadtest.test.cjs` | 模拟验证调度和统计边界，不压真实服务器 |

调用顺序：点击开始 → getSavedSession校验已保存身份 → validateLoadOptions限制目标/数量 → runHttpLoadTest启动N个worker → 同源API → 已有API/RPC/数据库 → 读取响应/统计 → 每500ms发布快照 → React渲染。开始期间锁参数并防止重复启动；停止通过AbortController通知所有在途请求。达到401会停止后续请求，401本身失败、其他取消单列。退出页面不回写已销毁组件。

JSON报告只含导出时间、站点origin、模型说明、实际本轮参数和最终指标，不含token。页面不保存报告或测试状态到localStorage；需要保留对比请主动下载。

## 本次验证

已运行类型检查与Node模拟测试：新6项覆盖白名单/参数、并发预算、身份/缓存选项、错误响应/解析/完整响应体计时、手动停止和定时清理、超时与401分类。与已有4组共36项通过。生产构建结果见当日任务。

未执行真实服务器压力、账号写入、Playwright或浏览器视觉验收，也没有服务器CPU/内存数据。本机测试通过不等于已获得服务器QPS。

## 如何在前端验证

先保持默认好友接口，设并发1、时长5秒、上限10，点击开始；核对Network实际请求数与面板、JSON导出。再设较长时长，在请求进行中停止，确认后续不继续发请求。在开发工具阻止该请求时应显示网络失败；阻止解除后重新测试。历史页填无权限ID应有失败，不能显示全成功；未登录时不应发请求。

使用同一目标、数据量和时间窗口逐步增加并发，对比成功QPS、P95/P99、失败分布；同时在服务器观测CPU/内存/数据库。生产站点需重新上传本次web/dist全部内容，已有Nginx的try_files回退允许直接打开/loadtest，无需增加后端路由。具体发布见[Web部署](../deploy/web.md)。

## 限制与后续学习

浏览器连接池、HTTP版本、页面后台节流、前端绘制/统计、测试机与网络都可能成为瓶颈，任务数量不是TCP连接数量，也不是用户数量。2026-10-20按用户要求移除并发30上限；仍验证正的安全整数，并按请求上限裁剪任务数量，避免创建领不到请求的空任务。其他时长/请求预算/超时限制保持。只读查询仍会消耗实际服务器资源；测试时保持页面前台，先小负载，不把浏览器端测试等同专业独立负载发生器。

WS并发连接、消息确认与实收继续使用[已有WS工具](ws-loadtest.md)。群广播、开放模型HTTP压测、分布式负载与服务器资源采集尚未实现；当前页面明确显示未采集CPU/内存，不用随机值或模拟值填充看板。

## 18 QPS截图后的优化排查（2026-10-20）

用户提供50并发/30秒好友列表截图，完成约18.2 QPS、P95约3442.5ms、P99约3879.5ms、547完成全成功、50到时取消。此为用户实测当前浏览器/Vite/公网链路，不能认定服务器极限18~20 QPS。

静态核对真实代码：social RPC ListFriends按CountByUserID→FindByUserID→UserRpc.GetUsers串行执行；用户RPC的UserModel.FindByIDs已是一次IN批量查询，不是每好友一个RPC。非空页通常涉及3次SQL、额外一次用户RPC。FindByIDs当前选userRows全部字段，包含password_hash，GetUsers只返回Id/Name；可后续新增只查id/name的数据访问方法，不能随意把现有返回完整User的通用方法改残。

优先定位：浏览器Network看Protocol/Queueing或Stalled/TTFB；localhost明文HTTP连接并行受限，50任务不等于50真实网络连接。浏览器HTTP/1.x常见同域约6并行连接，见[MDN连接管理](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Connection_management_in_HTTP_1.x)。这只是待验证假设，若单条网络约0.3秒，则6并行约20次/秒只是解释性算例，并非本次实测分解。先用独立负载工具或真实生产站点对照，不能靠继续增并发排除浏览器瓶颈。

之后采集Nginx request_time/upstream_response_time以及RPC各阶段耗时。只有日志表明数据库慢再查SHOW INDEX及EXPLAIN：仓库friend.sql已有unique(user_id,friend_user_id)，并不等于where user_id/order by id一定最优。确认扫描/排序代价后再考虑(user_id,id)，见[MySQL ORDER BY优化](https://dev.mysql.com/doc/refman/8.0/en/order-by-optimization.html)。未对云数据库执行EXPLAIN或新增索引。

按测量决定候选优化：昵称只查必要字段/复用用户资料缓存；列表和count的查询优化或协议改为hasMore省count；缓存必须明确好友增删/昵称修改失效和允许陈旧范围；连接池以WaitCount/WaitDuration及数据库资源为据，不盲目调大。当前go-zero1.10.3本机源码sqlmanager.go默认maxOpen/maxIdle均64，并非默认只有1条连接。此轮仅审阅/指导和文档，无业务改动或新增性能结论。

