# Kafka聊天生产者接入学习

最新消费实现：[同进程按分区并行](kafka-partition-consumer.md)，共用现有连接Manager，分区0/1/2进入各自有界串行队列并独立批量同步提交。服务器性能与真实故障恢复待验证；后文单循环说明为历史学习步骤。

2026-10-22最新状态：真实Kafka小流量已通过，消费高档出现背压；基于四段诊断已实现[批量同步提交](kafka-batch-commit.md)。保存/推送仍串行，应用层50条或100ms合并同步提交；Stop已改为取消→等待Run尾批→Close Reader。下文逐步学习记录中的“未接入/保持关闭”和旧关闭顺序为历史状态，当前服务器开关与部署以任务记录和实测为准。

## 当前范围

2026-10-22已实际核对KafkaConfig、WS internal/mq/producer.go、ServiceContext.ChatProducer初始化及main退出Close、go.mod的kafka-go v0.4.51均由用户加入；没有据此声称编译或网络验证通过。当前SendChatMessage仍同步Mongo保存/推送，Kafka开关应保持false。本次指导下一步实现事件与Publish，尚待用户写入。

## 参考与差异

阅读参考apps/task/mq/mqclient/msgtransfer.go、mq/mq.go、internal/handler/msgTransfer/msgChatTransfer.go。借鉴JSON事件和共享生产者，不复制Background无限等待、直接打印消息正文、消费端每次生成新数据库ID。参考用go-queue，本项目直接使用其底层同类kafka-go以明确Key/确认/超时；保持既有go-zero服务骨架，不新增原生RPC或练习服务。

## 文件与流程

- apps/im/ws/internal/config/config.go：可选Kafka配置，默认不开启。
- apps/im/ws/internal/mq/producer.go：已存在初始化、参数校验、Hash/RequireAll/同步写入、Close；拟新增Publish(ctx,event)。
- apps/im/ws/internal/mq/event.go：待新增版本1的ChatEvent、稳定消息ID、规范会话ID、双方用户ID、正文、Unix秒时间及校验。
- apps/im/ws/internal/svc/servicecontext.go和im.go：已加入共享依赖/释放，消息logic尚未调用。

后续事件构造一次→校验→JSON编码→以conversationID作Kafka Key→带请求context与配置超时调用WriteMessages。Publish内不生成新ID；明确重试同业务事件时复用原ID，消费者后续必须据ID幂等，不能凭ID存在就宣称客户端重试或端到端恰好一次已实现。当前协议没有客户端幂等键，断线后新请求是否属于同业务消息仍未解决。

## 知识与数据

事件字段Version/ID/ConversationID/FromUserID/ToUserID/Content/SentAt映射JSON；单聊会话ID按两用户ID从小到大连接，如16_17；消息ID预分配Mongo ObjectID，供后续直接落库复用。校验版本、ID、用户ID/禁止自身、会话ID匹配、非空正文、有效UTF-8及1000字符上限、正时间。

JSON为跨生产者消费者的消息协议，不是直接序列化浏览器请求；发送者由已认证的服务器身份提供，不能取客户端伪造的fromID。生产者本身不是权限校验，未来logic仍先调用权限RPC。

相同Key在分区数/Hash不变时进入同分区；并发生产/重试/消费处理仍需后续设计，不能只设置Hash就宣称严格业务有序。RequireAll只等待当前ISR，单副本无多副本容灾。

## 验证与边界

新增事件正常/反向同会话/非法输入及未启用Publish校验单测后，用户执行gofmt及go test ./apps/im/ws/...；命令尚未由代理执行。当前Enabled=false，不在主聊天主题随意写测试字符串；业务消费者、Mongo幂等保存、受理ACK/最终保存送达和前端/压测适配待实现。

已核对本机kafka-go v0.4.51/writer.go：WriteMessages在context取消后仍可能完成写入，因此超时不是确定未入队；不能对外宣称发送超时必定未写入，也不能盲目生成新ID重试。JSON编码生成独立byte slice，返回后不修改传给writer的内容。

部署网络/主题见[Kafka部署](../deploy/kafka.md)。Writer构造不代表连接成功；真实Go生产消费、重启恢复/幂等/顺序、同106000场景对照均未验证。

## 2026-10-22用户完成生产者方法后的核对

ChatEvent事件/校验/构造和Publish(ctx,event)已实际存在，用户提供WS全部目标测试通过；尚无真实Kafka写入证据。本轮下一步指导在自定义chatlogmodel.go增加InsertIfAbsent，不修改chatlogmodelgen.go或同步路径。使用固定事件ID插入，重复键再按ID读取并比较ConversationID/GroupID/FromUserID/ToUserID/Content/SentAt；匹配视作已保存，不匹配报冲突，不能覆盖既有ReadAt/CreateAt/UpdateAt。

方法返回bool只代表是否新插入，不代表是否已推送；未来消费者重试已保存消息时不能因为bool=false就直接跳过推送，否则可能丢失“已落库、未推送即崩溃”的实时通知。推送本身可能重复，前端仍须按稳定消息ID去重。该幂等方案尚待用户实现及真实Mongo重放/冲突/并发/状态保留测试，当前不能宣称实现端到端恰好一次。go test通过若仅已有测试，不等于验证了Mongo唯一键及并发行为。

## 消费者第一步（指导待实施）

已核对自定义InsertIfAbsent实际代码存在。下一步consumer.go通过小接口chatStore仅依赖该方法，NewConsumer用现有KafkaConfig，GroupID启用时必须非空。使用FetchMessage而非ReadMessage，CommitInterval=0，在事件JSON/Validate/Key匹配校验、已确认Mongo保存成功后同步CommitMessages；消费异常停止，不跳过或提交后续offset。FirstOffset只影响新组/没有已提交offset的起点，重启仍读取组已提交进度。

初版一个处理循环，3分区数据交给该循环串行处理，不是最终吞吐方案；此步不启动消费者、不启用开关，尚未实现实时推送。后续推送补进成功处理/提交链路，客户端按ID去重；不能先启动本初版并假称已实现完整投递。毒消息目前拒绝并停止，后续需明确告警/隔离/人工恢复，不静默丢弃。关闭/取消和消费失败后服务健康策略待接入。测试命令go test ./apps/im/...待用户执行，尚无真实Mongo重复/并发/重启验证。


## 消费者保存后推送（2026-10-22指导，待用户修改）

实际consumer.go已存在，读取/校验/幂等保存/同步提交循环已实现，未启动或真实联调。下一步给Consumer传入与handler共用的connection.Manager，添加forwardMessage，以现有types.ChatMessage编码，调用Client.SendContext尝试接收方所有在线连接；保存成功后（包括重复事件）都执行。离线/坏连接以Mongo历史记录兜底，失败连接关闭，不能将网络写成功称接收人已读或已确认。上下文取消/处理超时则停止且不提交；推送可能重放，需后续前端按消息ID去重。

参考apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go先落库后Transfer，本项目采用现有本地连接表、不新建网关RPC；仅适合当前单WS实例。当前仍未提供发送方最终持久化回执、消费者生命周期及失败健康处理，不得启用正式异步链路。该步未代改业务或执行测试；用户完成后gofmt与go test ./apps/im/...，真实离线/坏连接/重放验证待执行。


### 消费者依赖初始化（指导待实施）

实际delivery.go与Consumer连接依赖已存在，但saveMessage末尾尚未调用forwardMessage；先补调用再初始化。ServiceContext计划先构建共享Connections与ChatLogModel，给NewConsumer传入同一对象，并保存ChatConsumer；构造失败关闭已创建Producer。main登记Close但本步不运行Run/不启用Kafka。后续必须完成退出等待及消费错误处理，不能仅开goroutine忽略错误。当前未代改业务或验证生产消费。


### 消费后台任务封装（2026-10-22指导，待实施）

ServiceContext初始化与main Close已存在，saveMessage也已接推送。下一小步新增ConsumerTask，以取消context停止新处理，关闭Reader并等待Run结束，容量1错误通道向入口报告异常，sync.Once避免重复清理。暂不调用或开启Kafka。消费失败不能静默继续受理；后续入口需明确失败退出/拒绝发布及先停止受理的清理顺序。本机go-zero1.10.3 rest.Server.Stop仅logx.Close，不能作为HTTP停服API；参考task/mq/task.go服务组方式不能机械套用，需结合WS连接生命周期。未代改业务/运行测试。


### 入口启停指导（P10-57，待用户实施）

拟在主包consumer_runtime.go封装启用判断、StartConsumerTask、proc.AddShutdownListener(Stop)和消费错误监视；main保存stop并defer调用，移除重复Reader.Close。消费故障先显式Stop和Producer.Close，再退出码1终止进程，避免静默停止消费继续受理。os.Exit跳过defer，关键清理必须显式执行；此为当前学习版故障快速退出，现有WS连接随进程终止，未完成请求结果可能未知，不声称优雅排空。原事件ID/Mongo幂等仍须保障重放，毒消息可能导致重启循环，待补告警/隔离流程。

Linux依靠go-zero proc信号监听清理；Windows polyfill不注册该监听，Ctrl+C尚无同等保证，应后续验证或补跨平台管理。配置仍false，当前同步业务不变，无真实消费/故障验证。部署不变，不要求重新部署，先用户gofmt/go test检查后再做发送/协议/压测适配。


### 单聊发布分支与受理协议（P10-58指导，待用户实施）

当前入口ConsumerTask启停已存在，SendChatMessage尚未发布。拟在参数校验、群聊分支及好友权限之后按Kafka.Enabled调用publishChatMessage；关闭时保留同步Mongo链路，群聊不切换。事件仅生成一次ID；发布前预编码ChatPublishResult两种响应：type=chat_publish_result，status=accepted表示Broker确认，unknown表示未获确认但可能入队，并携带id/fromUserId/toUserId/content/sentAt和可选message。handler继续透传logic返回JSON，不将accepted称Mongo落库或对方接收。Publish失败保守unknown，日志仅ID/错误不写正文或令牌；不换ID重试，不同步降级落库造成重复。

发送方最终持久化回执尚未接入；consumer可能比accepted先完成，后续前端状态必须按ID去重且只前进，unknown不能触发自动新请求。已有工具只认识原同步chat，需适配后再启用Kafka并复测，不能把入队ACK与原落库ACK比较。原始客户端请求无幂等键，断线新请求去重仍有限。当前仅指导、未代改/运行；Kafka=false，真实发布、故障恢复与性能收益未验证。


### 发送方持久化结果通知（P10-59指导，待实施）

当前ChatPublishResult与发布方法已存在；消费者仅通知接收方，下一步修改delivery.go，落库后向接收方发送chat/delivery=stored，再根据接收方网络写入计数向发送方所有当前连接发送同ID的chat（stored或forwarded）。抽取sendToUser共享有界写入及坏连接关闭；任何父context取消/总超时返回，离线/单条失效连接仍以历史兜底。仍在此处理后提交offset；重复消费不得跳过双方通知，前端按ID去重。forwarded不是客户端接收或已读确认，发送方离线或坏连接时通知不保证送达。

消费者最终chat可能早于handler的accepted/unknown响应，前端需按同一ID合并、持久化状态不退回受理未知；压测应分别统计受理和最终保存，不能以accepted当保存成功。Kafka保持false，未代改代码/运行测试，无真实消息或性能验证。


### 前端状态基础（P10-60指导，待用户实施）

消费者双方通知已实际存在。读取web/src/hooks/useChat.ts发现seenMessageIds遇同ID即return，异步accepted后最终chat将被吞；ChatPanel目前所有带ID消息都rememberMessages，异步入队ID不能作为已保存证据。本小步仅新增chatPublishResult校验、ChatEntry.accepted、chatState合并纯函数与accepted标签，未接收消息回调，前端适配仍未完成。

复用isChatEnvelope校验单聊字段，受理结果只接受当前发送人、accepted/unknown及可选文本message。状态按证据保留更高阶段，stored及以上不退回accepted/unknown。后续需按ID更新、已知ID不清下一条pending、区分缓存历史与未落库状态，真实HTTP历史应提升保存证据；当前无客户端请求ID，多端同正文发送的pending关联仍有歧义。Kafka=false，未代改前端或执行构建。


### 前端实际适配完成（P10-61，2026-10-22）

用户明确授权代理修改前端，已实现受理校验/accepted状态、同ID状态更新与去重、最终状态不降级、真实历史保存证据优先以及未落库消息不写历史缓存。19项单测/回归、8个真实React/Edge隔离模拟场景、TypeScript与临时目录Vite打包通过。[前端实现和限制](kafka-chat-frontend.md)。没有修改Go或Kafka开关，没有真实消息/数据库写入；压测工具状态适配、真实生产消费/异常恢复和关闭时受理窗口等后端问题仍待完成，Kafka应保持false。


### 压测工具V3完成（P10-63，2026-10-22）

用户明确授权代理修改压测工具，已完成共享Go测量/突发调度、阶段与时序/受理延迟、报告/CLI/Python包装器及Web控制页适配；默认等待保存不变，另有accepted+maxInFlight观察有界积压。Go测试/vet/Linux构建、前端16项测试/浏览器模拟/类型/打包、Python7项测试与只读dry-run通过，未真实发压或开启Kafka。下一步真实小流量端到端/故障恢复与相同参数对照，见[开发和运行说明](kafka-message-loadtest.md)。不把模拟结果或受理速率当Kafka落库性能收益。
