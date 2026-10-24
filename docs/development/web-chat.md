# 前端在线单聊

## 2026-10-19 QQ风格消息侧栏

消息页采用QQ式独立会话列表，已接入GET /api/im/conversations：每页20条、滚动分页、点击“消息”同步首页、错误重试，替代逐好友扫描最新历史。账号缓存用于首屏预览，已确认实时消息与HTTP按消息ID合并，不倒退预览；联系人和WS生命周期保持。类型、生产构建与17项模拟测试通过，未使用Playwright或操作真实账号；完整人工验证见[消息侧栏](web-conversations.md)。

## 2026-10-14 历史消息无限滚动

当前前端已接入GET /api/im/messages/:friendUserId：打开会话查询最新20条，通过响应nextCursor/hasMore继续查询，向上滚动接近顶部时自动加载下一页。内容不足一屏时顶部可见会继续补页；加载失败保留原游标/记录并提供重试，结束时显示没有更早消息。按发送时间/同秒ID从旧到新显示，消息ID合并历史与实时记录，实时状态优先。

新增web/src/types/im.ts、api/im.ts和hooks/useChatHistory.ts；ChatPanel接历史Hook，Vite新增/api/im到8891代理。请求复用auth.request携带JWT，AbortController及busy标志避免并发翻页/聊天切换污染；响应校验双方ID、消息ID、分页游标推进及数据形状。HTTP查询不接受当前用户ID，身份由API从JWT读取。

向上加载前记录首个可见消息及其相对位置，useLayoutEffect恢复滚动锚点，禁止浏览器自动锚点干扰。底部阅读时跟随新消息；阅读历史时保持位置，显示新消息数量和回到底部按钮；自己发送后滚底。分页单次20条，历史记录不因实时缓存500条上限而被丢弃，当前会话另行记住已确认实时记录；切换会话后重新查询。当前未使用虚拟列表，大量历史渲染的性能优化待实际需要。

历史查询结果不包含实时推送/已读状态，自己发送的旧消息显示历史消息/服务器已保存，不虚构已推送或已读。首次加载可读到会话中的离线保存消息，但重新连接自动补齐全部离线消息、接收确认、可靠重试仍未实现。历史接口有内容不等于持久化写入已经由代理验证。

实际检查：web目录TypeScript --noEmit、Vite build通过，输出临时baiyun-chat-history-build-20261014，源码diff --check通过。未运行Playwright、浏览器、HTTP接口或数据库测试；服务未启动/重启。使用前需IM RPC8082和IM API8891运行最新代码、WS最新代码，重启Vite启用新代理。服务器生产/API转发仍待部署，见[Web部署](../deploy/web.md)。此前仅显示本次会话/刷新清空/历史未接入说明属于历史状态，本节取代。

## 2026-10-14 保存与推送状态

后端源码已实现先Mongo保存再尝试在线推送，发送方返回delivery:stored或forwarded，接收方chat帧无delivery。前端useChat已增加id、stored/forwarded状态；发送方缺状态或缺合法24位消息ID提示协议不一致。stored显示服务器已保存/尚未在线推送，forwarded显示已保存并在线推送/未确认已读。已返回消息ID显示在气泡下，待返回消息收到确认时补ID和服务器时间。

同一页面按最近500个服务器消息ID忽略重复帧，先检查旧ID避免重复确认误结束下一条同正文消息；不同ID的同正文仍是独立消息。此去重仅针对重复帧，客户端重发生成不同ID仍可能重复入库，不等于可靠幂等。页面消息最多500条，刷新后尚不加载历史，stored也不能说明接收方补取已完成。

按用户要求未运行Playwright、接口/数据库或浏览器测试。仅TypeScript和Vite构建通过，产物在临时baiyun-chat-storage-build-20261014，未重启服务；后端只静态审阅，实际Mongo保存尚待用户验证。历史记录中的sent文案及前端忽略ID描述已被本节更新取代。

2026-10-13后续：用户确认在线双账号互发正常，记录为用户实测；代理未追加运行测试。消息存储与离线补取进入P7，仍未实现。

2026-10-13：前端已接入现有WS协议；TypeScript检查和Vite打包通过，按用户要求没有进行浏览器、接口或双账号运行测试。此状态不代表端到端验证完成。

## 目标与参考

登录后建立聊天连接，通过好友资料的“发送消息”进入单聊。接收消息时更新最近会话和本页面未读提示。原有好友申请、通知、分页和删除入口继续使用现有组件。

参考 `go-im/apps/im/ws/websocket/server.go` 的 SendByUserId/Send、`connection.go` 和 `message.go`，结合本项目 `apps/im/ws/internal/types/message.go` 和 `logic/sendmessage.go` 的真实字段；不复制参考ACK协议。后端使用一位用户多条连接、双向好友权限及安全发送；前端只显示当前服务支持的发送结果。

## 文件职责与调用

| 文件 | 职责 |
| --- | --- |
| web/src/hooks/useChat.ts | 登录后建连接、解析消息、发送、关闭与结果状态 |
| web/src/components/ChatPanel.tsx | 会话消息、输入框、发送按钮与状态 |
| web/src/components/DesktopWorkspace.tsx | 共享连接、最近会话、未读提示、聊天入口 |
| web/src/components/FriendDetails.tsx | 好友资料的发送消息按钮 |
| web/vite.config.ts | /ws 代理到8890，保留Origin |

Workspace → useChat → 同源 /ws → wsConnectHandler → SendChatMessage → CheckChatPermission → Manager.Get → Client.Send。目标连接收到JSON；发送连接收到相同JSON后，将待返回消息更新为“服务器已转发”。

## 协议与状态

浏览器子协议为 `baiyun` 与当前会话JWT；客户端只发送 `toUserId` 和 `content`。服务端提供 `fromUserId`、`sentAt` 和 `type:chat`。`type:error/message` 显示后端业务错误，如离线或好友权限拒绝。令牌不放URL、不打印日志。

HTTPS页面使用wss，HTTP页面使用ws。连接归登录工作区管理，切换资料/好友不关闭；退出、令牌变化、组件卸载和手动重连关闭原连接。React StrictMode清理旧连接，旧连接事件不会更新当前状态。

消息状态：等待返回、服务器已转发、发送失败、结果未确认。写入成功不代表对方已读。当前协议没有消息ID，前端每条连接仅允许一条消息等待返回；30秒未返回会标记结果未确认并关闭旧连接。断线不自动重发，也不自动恢复历史。重连按钮只建立新连接。

消息非全空白，最多1000 Unicode码点；Array.from统计与Go的RuneCountInString对应。Enter发送，Shift+Enter换行，中文输入法组词时Enter不发送。React按文本渲染正文，不执行HTML。输入不因等待服务器结果而误显示成功。

最近会话和未读提示保留在当前页面内存中；收到未提供昵称的用户先显示用户ID，选择好友后使用其昵称。未读仅表示当前页面尚未打开对应会话，不是服务端已读状态。最多保留最近500条消息，刷新、退出或切换账号清空；切换聊天会清空未发送草稿。

## 使用与验证状态

运行依赖：user RPC/API、social RPC/API、im WS，以及已有MySQL/etcd。详见 [WS运行](../deploy/im-websocket.md) 和 [Web部署](../deploy/web.md)。前端运行 `npm run dev`，访问 `http://localhost:3000`，来源需在WS AllowedOrigins中。修改Vite代理后需重启开发服务器，WS也需要运行最新转发代码。

用户可用普通窗口和无痕窗口登录两个互为好友的账号，分别点击对方资料“发送消息”。两个页面显示聊天已连接后互发。关闭接收方页面再发送，应提示离线；好友关系解除后发送，应显示权限错误。当前仅提供手动操作说明，本轮没有执行这些操作或改变数据库。

实际检查（web目录）：使用本机Node执行 `node_modules/typescript/bin/tsc --noEmit`、`node_modules/vite/bin/vite.js build`，均通过。未运行Playwright。生产dist中没有Vite代理，必须部署/ws反向代理。

## 后续

待用户确认双账号真实结果；后续增加消息ID、持久化/历史查询和服务端已读，才能支持可靠重试和跨设备消息同步。当前WS单实例连接管理不支持多实例跨进程转发。

2026-10-13截图排错：页面显示消息格式异常/等待返回。只读核对8890仍为10-12 23:40启动的PID23336（父32992），使用临时im-runtime.yaml；SendChatMessage于10-13 21:13修改、handler于21:26修改。运行进程早于转发实现，须重启最新WS；当前源码字段与前端校验一致。旧回显仅toUserId/content不满足type/fromUserId/sentAt，符合截图，但本轮未捕获实际帧，不把推断当抓包结论。未重启/测试/改业务，指导用户停止已核对进程后启动最新源码，再在两窗口重连。Go run不自动热更新。

用户授权重启WS：精确核对旧23336/父32992为本项目go run后停止，隐藏启动最新apps/im/ws；沿用原临时im-runtime.yaml，NO_PROXY=*仅新进程继承。8890新PID11616，stderr为空，日志baiyun-ws-restart-20261013-214413。本轮未运行接口/浏览器测试，也未修改业务/运行YAML。下一步两账号页面点击重新连接后直接互发。

2026-10-14历史API logic静态核对通过：从ctxdata.GetUserID读取身份，透传目标/游标/limit到ImRpc，返回值切片/nextCursor/hasMore。未构建或HTTP验证。下一步用户补前端types/im.ts（消息/分页响应）、api/im.ts复用request携带JWT和AbortSignal、Vite /api/im→8891代理；现有三个均不存在。此步只请求层，不等于无限滚动已完成；后续hook按目标重置/中止旧请求、ID去重、首屏反转、顶部触发及滚动锚点。API无令牌默认401空正文，request已有兼容，统一回调可后续沿用社交入口。未代改业务或运行。

2026-10-14用户授权重启前后端：初查八端口均无旧监听进程；七后端Go build通过。隐藏启动user/social/im RPC（8080 PID31524、8081 PID1840、8082 PID21720）、user/social/im API（8888 PID3044、8889 PID27248、8891 PID8568）、WS（8890 PID26788）和Vite3000 PID4980。NO_PROXY=*仅Go子进程继承，未改持久环境。日志及清单C:/Users/29417/AppData/Local/Temp/baiyun-runtime-20261014-104822，指针TEMP/baiyun-runtime-current.txt。

WS首次启动失败：正式im.yaml中SocialRpc Etcd Hosts末尾多引号，导致发现地址含引号并超时。依据原配置只修一处引号写最新临时im-runtime.yaml并隐藏启动，保留最新Mongo配置；正式源YAML未改，需用户修该行后再切回。以实际-f临时路径识别WS。修正后stderr空，八端口均监听。社交RPC初期有单条bad resolver state日志，后续8081持续监听；未以此推断真实业务成功。

启动健康核对：前端HTTP200，IM API直接及Vite代理历史路由无JWT均401，说明代理/鉴权入口可达。未登录、未读写业务数据库、未运行Playwright或聊天历史功能测试。下一步用户刷新localhost:3000并打开好友聊天，验证历史/上滚；RPC/WS代码持久化与分页真实结果待用户确认。


2026-10-19：已接入[持久化未读与可见消息已读报告](web-read-state.md)，替代页面seen计数。类型/26项模拟测试/构建通过，真实界面验收待用户；发送方阅读状态需重新打开会话同步，当前不含WS已读通知。


2026-10-20：群聊入口及复用ChatPanel已经接入；group_chat与chat分别验证目标，单聊摘要排除群消息，群不调用单聊/read。新群功能见[分阶段群聊文档](groups/README.md)，真实三账号验收待执行。


## 2026-10-22 Kafka异步状态适配

本节更新此前仅按ID忽略重复帧的描述：现在同ID通知更新原消息，accepted/unknown不覆盖已有保存/推送状态。新增受理校验、已受理文案、历史合并及缓存持久化证据过滤，保留同步单聊与群聊。真实HTTP历史能提升unknown/accepted显示为已保存；受理本身不进入历史缓存。断线不自动重发，已受理消息保留等待保存/核实提示。详见[Kafka聊天前端状态适配](kafka-chat-frontend.md)。本轮19项单测/回归、8个浏览器模拟场景、TypeScript与临时目录生产打包通过，不代表真实服务器Kafka验收或工具指标适配完成。
