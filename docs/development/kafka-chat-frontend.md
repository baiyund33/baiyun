# Kafka聊天前端状态适配

## 范围与当前状态

2026-10-22实现聊天前端对异步单聊的受理/最终保存通知适配，保留原同步单聊及群聊协议。用户授权代理直接修改前端；本任务未修改Go、Kafka配置、服务器或压测引擎。Kafka仍须保持关闭，待压测工具适配与真实链路验收后再开启。

## 参考与设计

依据当前项目apps/im/ws/internal/types/message.go、logic/publishmessage.go及mq/delivery.go核对协议。参考项目apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go借鉴先保存再通知，本前端沿用本项目React/useChat，不复制参考自定义WS、消息字段或消费端生成新ID。已在此前消费者步骤阅读参考，本轮检查实际协议与已有useChat/chatEnvelope/ChatPanel/recentConversations。

## 文件职责

- web/src/lib/chatPublishResult.ts：校验chat_publish_result、accepted/unknown、当前发送者、单聊目标、ID、正文和时间；复用chatEnvelope校验，不修改原对象。
- web/src/lib/chatState.ts：合并同一消息的状态，保留已读证据，判断哪些状态能作为已保存证据，并检查同ID不可变内容一致性。
- web/src/hooks/useChat.ts：识别受理结果与原chat/group_chat，按ID更新消息；维护近期ID信息避免旧通知清掉下一条pending；断线提示保留已受理事实，不自动重发。
- web/src/components/ChatPanel.tsx：显示已受理/未知/保存/推送状态；真实历史优先于受理/未知，保持已读状态；仅已证实持久化的实时消息进入rememberMessages。
- web/src/components/DesktopWorkspace.tsx：会话摘要显示已受理，持久化缓存排除仅受理/未知；同ID已保存摘要优先于未确认实时状态。
- web/tests/chat-kafka.test.cjs：协议和状态纯函数验证。
- web/tests/chat-kafka.e2e.cjs：真实React组件与Edge浏览器、模拟WS/历史API的隔离验证。

## 消息流程与状态

发送后本地pending；收到chat_publish_result/status=accepted表示Kafka确认，补入服务器ID并释放当前连接的发送等待，不等于MongoDB保存。unknown表示发布结果不确定，不自动重新发送。

消费者返回同ID的chat/delivery=stored或forwarded后，更新原气泡。接收人的chat视为received。forwarded只表示至少一条接收方连接网络写入成功，不是接收方ACK或已读。原同步单聊与群聊仍直接处理chat/group_chat。

合并优先级：pending < failed/unknown < accepted < stored/received/history < forwarded。只用于同一消息；同ID内容冲突报错而不改写正文。先收到stored再收到accepted/unknown时不降级。真实HTTP历史查询证明落库，显示不再保留受理或未知错误；历史本身不证明在线推送。

近期ID先查再匹配pending，迟到的旧通知不结束下一条同正文请求。支持大小写ObjectID归一化，保存readAt最大值；每页内存消息最多500条，近期服务器ID最多5000个，不承诺无限时段去重。更早通知超出窗口不具备相同关联保证。

## 断线及边界

未收到响应的pending在断线或30秒超时后标unknown，超时关闭旧连接防止迟到匿名结果混入下一请求。已经accepted的消息断线后仍保留受理事实，提示保存结果待核实，重连后的同ID最终通知继续更新；不会自动重发。没有收到最终通知但连接正常时仍显示等待服务器保存，不编造保存失败。

当前服务器没有客户端请求ID，初次响应只能按当前唯一pending的目标/正文关联。多端同时向同一好友发送相同正文时仍有歧义，前端不能独自证明请求归属；后续如需严格关联，应由前后端共同增加请求ID。断线后的新请求也未实现业务幂等，不能把前端去重称为端到端恰好一次。

前端完成不等于压测工具适配：Go WS/消息突发引擎尚需区分受理、最终保存和接收，并按ID处理乱序/重复通知。开启前完成真实broker/Mongo/故障恢复验证。本次未运行真实登录、消息写入或服务器压测。

## 验证记录（2026-10-22）

项目根目录PowerShell实际执行：

```powershell
node web/node_modules/typescript/bin/tsc --project web/tsconfig.json --noEmit
node --test web/tests/chat-kafka.test.cjs web/tests/recent-conversations.test.cjs web/tests/read-reporter.test.cjs
```

结果：TypeScript通过；19项纯函数/会话缓存/已读回归全部通过。

浏览器模拟测试需要可用Playwright（现有运行时模块，无新增项目依赖）及Edge：

```powershell
# 按本机安装设置；如果项目能直接require('playwright')可省略此变量。
$env:BAIYUN_PLAYWRIGHT_MODULE = '<本机Playwright模块绝对路径>'
node --test web/tests/chat-kafka.e2e.cjs
```

本机无头Edge实际通过8个子场景：受理后最终通知；最终先到/旧通知不清下一条；unknown后恢复且不重发；断线重连；HTTP历史提升保存证据；无效身份/同ID冲突；原同步单聊/接收方/群聊；超时不重发/切换账号清理。测试仅监听127.0.0.1临时端口，所有API/WS均模拟，无真实凭据或数据写入。

生产打包实际执行Vite build至系统临时目录baiyun-kafka-web-build-663efbba6d904237aad15bce6c2555f7，通过（76模块）；未覆盖当前web/dist或启动/重启Vite。日常可在web目录npm run build，实际部署另按[Web部署](../deploy/web.md)操作。


## 2026-10-22后续压测工具状态更新

压测工具V3已实现受理/最终保存/实收分离及有界受理模式，原文“工具适配待完成”是本前端交付时的历史状态，详见[Kafka消息压测统计V3](kafka-message-loadtest.md)。真实Kafka服务联调仍未执行，业务开关没有由代理开启。
