# 前端单聊已读与持久化未读

更新：2026-10-19。前端已接入，本地类型检查、26项模拟测试和生产构建通过；真实双账号验收待用户执行。代理没有调用真实标记接口或改写MongoDB。

## 目标与边界

会话徽标使用服务器的 `unreadCount`，不再使用当前页面的 `seen` 清零。只有当前聊天面板中实际进入视口的对方消息，才向后端报告具体消息ID。后台标签页不报告；进入会话不代表整页消息已经阅读。

这是单聊功能，群聊的成员阅读状态不在范围内。当前没有后端WS已读通知，所以发送者要重新打开会话查询已读时间，不承诺实时出现“对方已读”。

## 参考与差异

- 参考项目 `easy-im-master/web-im/src/components/index.vue` 的联系人未读展示和服务端会话初始化。
- 参考 `easy-im-master/go-im/apps/im/ws/internal/handler/conversation/conversation.go` 的 `MarkRead`：按具体 `MsgIds` 报告、身份由已认证连接提供。
- 当前是React前端，使用已有JWT HTTP接口；不搬用参考项目的Vue、位图、消息队列或进入会话直接清零逻辑。

## 文件职责和调用链

| 文件（仓库相对路径） | 职责 |
| --- | --- |
| `web/src/types/im.ts` | 补充消息readAt、会话unreadCount及标记响应；readAt可选以兼容旧缓存与未带该字段的WS消息 |
| `web/src/api/im.ts` | `markMessagesReadApi`复用request自动加JWT，正文仅含messageIds |
| `web/src/lib/readReporter.ts` | 可见ID去重、250毫秒合批、每批最多100条、成功确认、失败重试及取消 |
| `web/src/hooks/useVisibleMessageRead.ts` | 筛选“对方发给本人”的消息，观察正文气泡与滚动视口交集，后台清空可见集合 |
| `web/src/lib/unreadCounts.ts` | 使用会话游标读取已加载页范围的服务器未读快照，完整成功后返回 |
| `web/src/hooks/useUnreadCounts.ts` | 可见页面5秒同步，标记成功后触发同步，回前台/恢复网络再次同步，取消旧请求 |
| `web/src/hooks/useRecentConversations.ts` | 记录已加载页数，向工作区提供未读快照、错误和刷新方法 |
| `web/src/components/ChatPanel.tsx` | 接入可见上报，显示同步失败重试及收到消息的同步结果；合并历史与WS时保留较大的readAt |
| `web/src/components/DesktopWorkspace.tsx` | 删除seen计数；会话/导航徽标使用服务器值，搜索不会改变已加载会话的未读合计 |

阅读报告链：`ChatPanel → useVisibleMessageRead → createReadReporter → markMessagesReadApi → JWT HTTP handler → API MarkMessagesRead → IM RPC MarkMessagesRead → Mongo MarkRead`。

未读链：`useRecentConversations → useUnreadCounts → fetchUnreadCounts → listConversationsApi → API/RPC会话查询 → CountUnreadByConversations → 徽标`。

## 学习要点与关键判断

1. 已下载不等于已阅读。只检查消息正文气泡与消息滚动容器、浏览器视口实际相交；向上滚动后才上报更早的消息。IntersectionObserver用于监听交集变化，滚动和ResizeObserver辅助重新检查布局，缺少观察器时仍可用滚动/窗口事件检查。
2. 页面隐藏时停止产生新批次；已经在可见时发送的请求可能完成，这是合法的已发生阅读。切换会话/退出则取消本地请求并屏蔽迟到响应；取消网络不保证撤销服务器已完成的更新。
3. `updatedCount=0`也成功，表示该批消息可能已经被另一页面标记，不当作失败。不使用这个数直接减本地徽标，而是重新查服务器快照。
4. 标记失败不提前确认，显示“重试同步已读”；手动重试、回前台或网络恢复可再次报告。每次请求最多等待15秒。未读同步失败保留旧快照并明确提示可能过时，不把失败伪装成0。
5. WS实时消息可能已经包含在服务器未读总数中，所以不再把本地WS条数加到服务器数字上。未读徽标最多延迟一个轮询周期，标记成功后250毫秒开始同步。
6. 徽标合计仅涵盖已展示的会话，未加载的后续会话不代表全局未读为0。后台停止新轮询；不是生产规模下的实时全局计数方案。

## 接口

`POST /api/im/messages/:friendUserId/read`，需要当前阅读者JWT：

```json
{"messageIds":["替换成实际收到的24位消息ID"]}
```

响应 `{"updatedCount":1}` 或重复报告时0。HTTP正文不传阅读者ID，API通过ctxdata取得JWT身份。ReadAt/UnreadCount的后端校验与旧文档兼容见[后端已读设计](im-read-state.md)。

## 实现与实际验证

- 先核对已生成API、三个查询字段映射以及JWT请求封装，再补前端类型/调用，最后接入视口上报和未读同步。不改Go业务、配置、API定义、数据库或部署文件。
- `web`目录执行本机Node对应的 `node_modules/typescript/bin/tsc --noEmit`：通过。
- `node --test tests/recent-conversations.test.cjs tests/conversation-pager.test.cjs tests/read-reporter.test.cjs`：26/26通过。新增9项覆盖去重/100条分批、0条成功、发送前离开视口、失败重试、切换会话后迟到响应、错误响应、未读分页快照、取消和JWT请求正文；均为本地模拟，不代表真实浏览器视口验收。
- `node node_modules/vite/bin/vite.js build --outDir <临时目录>`：56模块构建通过，产物写入系统临时目录的baiyun-read-state-20261019-113853，不覆盖仓库产物。
- 已运行Vite的根页及两个新增hook模块HTTP200；没有使用Playwright，也没有真实登录/发消息/标记已读。IM RPC/API需要用户确认已运行最新后端版本。

## 用户界面验收

前置：参阅[IM RPC部署](../deploy/im-rpc.md)、[IM API部署](../deploy/im-api.md)和[WebSocket部署](../deploy/im-websocket.md)，确保MongoDB及用户/社交/IM RPC/API、WS和Vite按当前配置运行。IM后端刚修改时应重启IM RPC与IM API。前端访问 `http://localhost:3000/`。

1. 用普通窗口和隐私窗口分别登录A、B，避免同源localStorage中两账号相互覆盖；双方是好友。
2. B停留在联系人页面，A给B发送3条。B回消息列表但先不打开该会话，等待约5秒，确认未读增加；刷新后仍可恢复。注意历史旧文档缺readAt也会算未读，原有徽标不一定从0开始。
3. B打开A的会话，实际看到的收到消息下方出现“已同步阅读状态”，相应未读数量随后减少。若有更早的未读消息未显示，徽标不应直接清零。
4. 长列表向上加载更多；只有正文实际进入视口的消息被报告。B停留旧消息处时A继续发送，底部不可见消息不应自动已读；回到底部后才报告。
5. B打开会话后把标签切到后台，A继续发送；B回前台并看到新消息后才报告。
6. A切换到其他页面再重新打开B的会话，从历史查询结果看到对应消息“对方已读”。此版本没有发送方实时已读通知。
7. 阻止标记请求或暂时停IM API，确认显示同步失败，未读不被本地强行清零；恢复后点“重试同步已读”。成功后刷新验证持久化。开发者工具Network可观察/read请求和GET /conversations，无需输出Token。

## 后续

真实视口、长分页、后台、异常重试、刷新重登及多设备最终一致性仍待验收。后续可实现WS已读事件及全局未读汇总，再减少轮询；本轮不新增中间件。

运行快照补充：3000/8082/8891均在监听（PID2100/14180/22208），本次没有重启；端口存活不证明Go进程已加载本轮后端代码，验证前由用户重启最新IM RPC/API。

2026-10-20运行验证：用户授权后7个Go服务最新源码readonly构建并重启、Vite重启，8端口正常；前端/用户Ping200、无身份社交/IM/标记/WS401。真实双账号视口和持久化验收仍待用户，见[当日运行记录](../tasks/2026-10-20.md)。
