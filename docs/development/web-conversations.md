# QQ风格消息侧栏与服务端会话分页

更新：2026-10-19。前端已接入服务端会话列表；类型、生产构建及17项模拟测试通过，真实账号界面验收待用户完成。

## 目标与参考

登录后默认显示消息侧栏：搜索和加号固定在顶部，会话行展示头像、昵称、最新消息、时间和本页面未读。好友管理、申请、通知、资料和单向删除仍从联系人页进入。

参考 `E:/code/go-zero-im/easy-im-master/web-im/src/components/index.vue` 的 `getSimpleChat → getContactsAPI → initContacts`，从服务端摘要初始化列表；视觉依据用户提供的QQ PC截图。参考使用Vue/lemon-imui，本项目复用React工作区，文本通过React渲染；没有复制参考项目的配置或引入群聊、MQ。

## 文件职责

| 文件 | 作用 |
| --- | --- |
| [types/im.ts](../../web/src/types/im.ts) | Conversation、LastMessage及分页响应类型 |
| [api/im.ts](../../web/src/api/im.ts) | listConversationsApi复用request携带JWT及取消信号 |
| [conversationPager.ts](../../web/src/lib/conversationPager.ts) | 每次请求一页，校验响应，维护游标、加载和错误状态，取消旧请求 |
| [useRecentConversations.ts](../../web/src/hooks/useRecentConversations.ts) | 把服务端分页、账号缓存和当前页面会话合并为React状态 |
| [recentConversations.ts](../../web/src/lib/recentConversations.ts) | 缓存白名单、账号隔离和消息新旧比较 |
| [ConversationList.tsx](../../web/src/components/ConversationList.tsx) | 会话行、空态、重试、滚动观察及加载更多入口 |
| [DesktopWorkspace.tsx](../../web/src/components/DesktopWorkspace.tsx) | 搜索、消息/联系人切换、实时预览及页面未读 |
| [DesktopWorkspace.css](../../web/src/components/DesktopWorkspace.css) | 紧凑侧栏、圆头像、滚动区域和窄屏布局 |
| [FriendsList.tsx](../../web/src/components/FriendsList.tsx) | 保留好友分页，分享已加载昵称 |
| [ChatPanel.tsx](../../web/src/components/ChatPanel.tsx) | 点击会话加载历史，并将最新历史同步为预览 |

## 真实调用流程

```text
登录 / 刷新
  → DesktopWorkspace → useRecentConversations
  → 先读当前账号缓存显示预览
  → createConversationPager.loadMore
  → listConversationsApi → request（自动携带JWT）
  → GET /api/im/conversations?limit=20
  → Vite → IM API8891 → IM RPC8082 → Mongo聚合 / 用户RPC补昵称
  → 校验并合并会话 → ConversationList
```

现在不再逐个好友请求最新历史来恢复侧栏。即使当前好友列表中没有某个聊天对象，服务端返回其历史会话时仍可展示。打开聊天窗口才按原规则查询该对象的历史消息。

### 分页与错误处理

1. 首屏每页20项。响应包括list、nextCursor、hasMore；nextCursor是末项lastMessage.id，不是conversationId或用户ID。
2. 会话列表底部进入可见区域时，IntersectionObserver以列表为滚动容器加载下一页；保留“加载更多会话”按钮，兼容不支持观察器或使用键盘的情况。
3. busy保护阻止重复翻页。成功才推进游标；失败保留已有会话和游标，点击“重试”继续同一页，不会重头扫描。
4. 点击左侧主导航“消息”图标重新请求首页；没有额外常驻刷新按钮。刷新成功后重建服务端已加载ID集合，后续再滚动加载。
5. 搜索只过滤已经加载的昵称、用户ID及预览内容。搜索期间不自动追取所有页面，可手动加载更多；这不是服务端全文搜索。
6. 空页正常显示暂无会话；网络或数据格式错误显示失败提示，不能伪装成空列表。接口错误沿用request已有处理，401会清理登录态。
7. 刷新取消旧请求，旧响应即使忽略abort也不能回写；退出/切换账号后dispose阻止旧账号状态更新。Workspace按session.id重新挂载。
8. 返回项校验双方ID、规范会话ID、ObjectID、倒序和游标推进。按对方ID合并，不产生重复行；这些前端校验不能替代后端鉴权。

### 缓存、实时消息与排序

缓存键仍为 `baiyun_recent_conversations_v1_<用户ID>`，最多200条摘要；不保存JWT、未读或失败草稿。缓存损坏、禁用或额度不足不阻断聊天。

首页成功前先展示缓存，失败也保留。首页成功后只展示已加载的服务端会话及本次打开/收到消息的会话；更早的缓存摘要随服务端下一页返回后再显示，避免把未加载缓存当成已分页数据。手动打开但未发送的空会话可以在当前页面显示；刷新后缓存可能短暂显示，服务端不返回空会话，因此首页同步后会隐藏。

`rememberMessages`合并已确认的实时消息，`rememberMessage`合并当前聊天加载的历史。已有较大消息ID时，迟到的旧HTTP页不能覆盖预览；消息排序与服务端保持ObjectID倒序，时间仅用于显示（尚无消息的手动会话按打开时间排列）。ObjectID顺序不等同于跨机器严格发生顺序。

自己的消息显示“我：”，发送中/失败/未确认仍显示本页面状态。未读只统计本页面收到的消息，打开会话后清除页面计数，不冒充服务端已读状态。WS连接不因切换侧栏重建。

## 运行与实际验证

执行目录 `E:/code/baiyun/web`，可用以下等价命令：

```powershell
node node_modules/typescript/bin/tsc --noEmit
node --test tests/recent-conversations.test.cjs tests/conversation-pager.test.cjs
node node_modules/vite/bin/vite.js build --outDir <新的临时目录>/dist
```

本轮实测：

- TypeScript检查通过；Vite5.4.21生产构建通过，52模块，产物位于系统临时目录 `baiyun-server-conversations-20261019-093500/final-dist`，未覆盖现有dist。
- 17项Node模拟测试通过：账号缓存、200条限制、损坏存储、新WS保护、鉴权请求参数、游标分页/结束、失败重试、重复触发、刷新/退出取消、异常归属/游标，以及组件静态渲染的空态、加载、重试和搜索提示。
- 测试只使用内存数据和模拟fetch；静态渲染不执行浏览器IntersectionObserver，真实滚动需下面人工验收。
- localhost:3000根页、更新的Hook和分页模块均HTTP200。八个服务端口3000/8080/8081/8082/8888/8889/8890/8891仍监听，未重启或修改后端。
- 没有使用Playwright、操作真实账号或执行消息数据库查询。之前逐好友扫描的测试已移除，不能用旧的12项结果代表当前方案。

### 你在页面如何测试

1. 打开 `http://localhost:3000/` 并刷新，登录已有账号。使用localhost符合当前WS来源白名单，勿改为127访问。
2. 等待“正在同步最近会话”结束。已有消息的对象应自动出现在左栏，核对昵称、最新内容及自己发送时的“我：”。没有消息的账号应显示暂无会话。
3. F12的Network筛选 `conversations`：首请求为 `/api/im/conversations?limit=20`。浏览器可能自动补页直到填满列表，不要求只出现一个请求；不再为每个好友请求limit=1的历史。
4. 超过20个会话时滚动到底，下一页beforeId应等于上页nextCursor；不重复会话，结束显示列表底部。数据不足20项时无法证明多页流程通过，可用此前文档的limit=1只读脚本验证后端游标，不能凭空伪造产品会话。
5. 点击某行应打开对应对象，历史仍能向上滚动。两账号互发后预览更新并置前；点击“消息”重新同步或刷新页面，预览应保留。
6. 用浏览器Network临时阻止 `*conversations*` 请求，再点“消息”：旧行保留并显示失败。取消阻止后点重试，应成功；不需要停止后端或修改配置。
7. 搜索一个已加载昵称，再清空；切换联系人、好友通知和资料，确认原功能仍可用。退出换账号，不能看到前一个账号的缓存。
8. 若已有删除好友但保留聊天记录的场景，核对它仍能从服务端列表出现；不要为了验收直接删除真实数据。

## 学习要点与限制

- Hook负责把数据交给页面；Pager负责“从哪里继续查”；组件负责“什么时候再查”。这三个职责分开后，错误重试不会影响消息发送。
- 会话是两个人聊天的摘要，不是好友关系，也不是全部聊天消息。conversationId标识双方，peerUserId标识当前用户眼中的另一方。
- 分页加载期间新消息可能使会话移到首页；当前不是快照分页，点击“消息”重新同步即可。大量数据下聚合性能、完整多页和离线回看仍待真实验证。
- 未实现置顶、免打扰、隐藏会话、持久化未读、群聊、可靠离线补齐或发送幂等；本轮不引入中间件或修改部署配置。生产环境仍需已有 `/api/im/` 反向代理，见[Web部署](../deploy/web.md)和[IM API部署](../deploy/im-api.md)。


2026-10-19：已接入[持久化未读与可见消息已读报告](web-read-state.md)，替代页面seen计数。类型/26项模拟测试/构建通过，真实界面验收待用户；发送方阅读状态需重新打开会话同步，当前不含WS已读通知。
