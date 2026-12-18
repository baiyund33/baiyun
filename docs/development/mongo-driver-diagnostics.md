# Mongo驱动连接池与命令耗时适配

## Mongo成功日志对照变更（2026-10-22）

后续noinfo日志按调用数加权：保存42375次均1.538399ms（前1.807311ms，降14.88%）；insert42375次均1.284611ms（前1.218624ms），平均差由0.588687降0.253787ms。业务checkout排除启动一次16.18267ms后，42375次均0.005698ms；推送均0.311347ms，commit902批均2.733664ms/折每消息0.05819ms，全无错误。分发等待均0.685627ms，仍有消费者队列背压。保存占保存/推送/commit累计约80.6%，并行累计不可等同墙钟比例；Fetch首个23.892秒包含空闲，不是Broker处理延迟。证据支持非命令路径开销减少，不证明全部由日志造成，也没有池不足证据。下一候选为分区内有界批量Mongo持久化，需重放幂等、部分失败和保存后有序推送/安全消费位置提交；尚未实现。附件仅诊断汇总，普通成功Info为0仍需用户计数确认。

复测7ff67a三报告已读：原500账号/3000条每秒30秒/accepted/在途2000下，42375条写入、受理、保存、接收及历史匹配全齐，250会话完整无错误；90000目标仍未达（47415在途限制、210账号忙、调度丢弃0）。实际写/发送窗口为1412.50条每秒，较上一轮39959条/1331.97条每秒增加6.05%；保存确认P99从3042.49ms降至2486.85ms，排空0.804秒。仅一轮对照，尚缺同窗驱动诊断和成功日志计数，不能确认变化全部来自日志开关，也不代表稳定保存容量或超过旧同步链路。下一步保留参数，导出19:47～19:50日志定位剩余耗时。

用户核对a042b2同窗InsertOne成功Info日志39959条，与消息数一致。用户授权后，WS入口im.go在conf.MustLoad后、依赖初始化前调用mon.DisableInfoLog，关闭本WS进程Mongo普通成功Info输出，保留Mongo慢/错误和chat_diag_latency；不改其他服务日志级别、连接池、消息处理或压测参数。当前go-zero1.10.3仍会在日志开关判断前序列化docs，因此本改动不保证去掉全部编码开销，不把此前保存/命令差值全归日志。

按用户安排本次未代运行gofmt、测试或部署。本地在项目根目录执行gofmt -w apps/im/ws/im.go，再执行go test ./pkg/chatdiag/... ./apps/im/models/... ./apps/im/ws/...；通过后仅同步im.go，诊断开关true重建im-ws，再原参数复测。保存三报告、同窗诊断和成功日志计数；普通InsertOne成功Info应为0（grep -c为0时返回码1是无匹配，并非服务失败）。实际性能收益待用户报告，不承诺提升。

## 当前范围

用于拆分分区并行后kafka_mongo_save整体调用变慢的原因。统计入口和监控适配已由用户测试通过，现已接入WS业务Mongo首次初始化并注册两个新指标；用户已完成入口/svc格式化及模型/WS/chatdiag测试，本地验证通过，服务器部署及真实采样仍待执行。用户要求后续自行执行命令，代理没有代跑这些命令或访问服务器，不声称已有真实驱动采样。

## 文件与参考

- `pkg/chatdiag/collector.go`：新增ObserveDuration，直接接收time.Duration，原Observe委托该方法，复用原有5秒窗口/计数/1ms直方图和锁外输出。
- `pkg/chatdiag/mongo.go`：MongoOption返回mon.Option，只在业务Mongo Client初建时设置PoolMonitor和CommandMonitor，不新建连接池、不启动日志任务。
- `pkg/chatdiag/mongo_test.go`：直接触发驱动事件的隔离测试，检查过滤、精确耗时累计、失败计数、禁用和边界，无需真实数据库；适配阶段已由用户测试通过。
- `apps/im/models/chatlogmodel.go`：用户此前已改为opts ...mon.Option并透传，模型/WS测试已由用户运行通过。
- `apps/im/ws/im.go`：依赖初始化前创建Collector，注册mongo_pool_checkout/mongo_command_insert，并传入WS ServiceContext；仍在依赖初始化后启动现有汇总。
- `apps/im/ws/internal/svc/servicecontext.go`：NewServiceContext接收同一个Collector，在首次NewChatLogModel时传入MongoOption，并保存到Diagnostics；不再由main事后重新创建统计器。

本次接口依据实际依赖mongo-driver/v2 v2.8.0的event/monitoring.go与go-zero v1.10.3的core/stores/mon/options.go、clientmanager.go：PoolEvent.Duration、CommandFinishedEvent.Duration为驱动提供的耗时；mon.Option可配置ClientOptions，且Client按URI复用，监控必须在首次初始化前传入。沿用本项目既有分层及[消费者诊断](kafka-consumer-diagnostics.md)，不是另建一个Mongo客户端来估计业务池。

## 指标与限制

| 指标 | 采样事件 | 范围 |
| --- | --- | --- |
| mongo_pool_checkout | ConnectionCheckedOut/ConnectionCheckOutFailed | 当前Client连接池取连接完成/失败耗时，不按数据库拆分 |
| mongo_command_insert | 指定数据库insert命令Succeeded/Failed | 包含请求/响应等待，不等于纯数据库执行时间，也不限定到单一集合 |

PoolMonitor忽略开始取连接、建连、归还等事件，避免同一次取连接重复计数。CommandMonitor忽略find、其他数据库等事件，直接使用驱动完成事件耗时，不建立RequestID样本表，不读取/打印命令、回复、凭据或原始错误。

errors计数表示对应驱动失败事件。CommandSucceeded不代表InsertIfAbsent业务最终成功，例如回复中的writeErrors或幂等重复核对需结合保存调用错误判断。重试可能带来多次事件，取连接次数与单条消息/insert次数不保证一一对应，不能用不同分位数相减推算排队时间。

MongoOption(nil, db)不修改已有ClientOptions。启用时设置这两类Monitor，本项目当前无其他监控回调；后续若引入其他Monitor需评估组合，不能默认多次SetMonitor会叠加。ObserveDuration沿用nil安全、未注册名称忽略、负时长归零、10秒以上溢出桶。分位仍是桶上界，累计时长保留驱动原值。

## 用户本地验证（PowerShell）

在E:\code\baiyun执行：

```powershell
gofmt -w pkg/chatdiag/collector.go pkg/chatdiag/mongo.go pkg/chatdiag/mongo_test.go apps/im/ws/im.go apps/im/ws/internal/svc/servicecontext.go
go test ./pkg/chatdiag/... ./apps/im/models/... ./apps/im/ws/...
```

适配阶段用户执行测试已通过：chatdiag4.198s、logic4.555s、mq4.760s；初始化接入后用户再次执行gofmt及上述测试全部通过（单测缓存，main/svc编译正常）。测试触发回调只能验证统计，不验证真实连接池/命令耗时或运行中的Go竞争。

## 初始化与部署状态

### 首轮真实驱动采样（2026-10-22）

用户a042b2对应日志：39959次业务取连接平均0.007232ms、错误0；另一次43.165ms属于初始化窗口。业务池等待占完整保存均值约0.4%，当前没有扩大连接池的主要证据。insert命令39959次平均1.218624ms，完整保存平均1.807311ms，平均差约0.588687ms；差值不能直接认定为日志/编码，也不能把命令耗时当纯服务端执行。insert及保存事件错误均0，报告历史核验全齐。

源码检查发现实际mon v1.10.3 InsertOne默认成功Info日志与docs JSON编码路径，本地未关闭；需用户核对服务器该轮成功日志数量，再考虑关闭成功Info的单项对照。DisableInfoLog保留慢/错误，但该版本在判断开关前仍执行docs JSON编码，不能承诺移除所有封装开销。该候选尚未实测、未改业务策略。

当前流程为main创建并注册Collector→NewServiceContext(c, diagnostics)→NewChatLogModel(..., MongoOption(...))→mon首次创建业务Client→启动已有汇总→开始消费。不能在Client已经按URI缓存后才添加选项；同进程后续共享该URI的模型会使用同一Client和Monitor。首窗口可能包含初始化Ping的checkout事件，分析时选择实际发送时间窗。三个工作队列分区处理量/积压专用诊断仍待实现，现有dispatch_wait是全局队列背压统计。

本地验证通过后统一同步pkg/chatdiag目录、apps/im/models/chatlogmodel.go、apps/im/ws/im.go及apps/im/ws/internal/svc/servicecontext.go，保留其他既有业务源码、正式YAML/.env和连接池容量。服务器无其他压测且已排空时，在/data/baiyun执行：

```bash
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build im-ws
docker exec im-ws printenv BAIYUN_CHAT_DIAGNOSTICS
```

不需重建Mongo或Kafka，也不因共享模型构造器的可选参数改动而重建im-rpc。等待至少一个5秒窗口后检查chat_diag_latency中两个新operation；calls=0说明没有已完成事件，不应假定监控失效或耗时为0。沿用[分区并行复测命令](kafka-partition-consumer.md)中的项目内配置，保持500账号/3000条每秒30秒/在途2000，保存三报告与同窗诊断。正式驱动监控采样与瓶颈结论仍待验证。
