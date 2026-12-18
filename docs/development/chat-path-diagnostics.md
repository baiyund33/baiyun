# 聊天链路分段诊断

2026-10-22扩展：[Kafka消费者四段诊断](kafka-consumer-diagnostics.md)复用同一开关和Collector，新增kafka_fetch/kafka_mongo_save/kafka_forward/kafka_commit；下文同步链路范围为初版记录，不表示Kafka分支也记录mongo_insert。

## 目标与范围

为单聊定量区分权限RPC、好友关系查询、MongoDB保存及MySQL连接池等待。初版分别统计正反向SQL；P10-37已将权限检查切换为一次双向自连接查询。保持错误响应、5秒Mongo操作超时与先保存再推送行为，不增加缓存、不修改连接池、不接入Kafka。已实现并本机测试，优化后的服务器同参数复测待执行。

## 参考来源与差异

已阅读参考项目 `apps/social/rpc/internal/svc/servicecontext.go`、`apps/im/ws/internal/svc/servicecontext.go`。沿用ServiceContext保存共享依赖；参考WS使用MQ客户端，当前项目保持同步权限校验和保存，仅增加本地可选诊断。读取本项目go-zero v1.10.3的sqlx/sqlconn.go确认RawDB返回同一连接提供器的底层池，不创建另一个池、不关闭业务池。

## 文件与调用流程

- `pkg/chatdiag/collector.go`：固定名称、固定容量直方图与5秒汇总；无外部依赖或新端口。
- `apps/im/ws/im.go`、`apps/social/rpc/social.go`：读取诊断环境变量、启动和退出回收；两个ServiceContext增加可空Diagnostics。
- `apps/im/ws/internal/logic/checkchatpermission.go`：调用SocialRpc.CheckChatPermission后记录permission_rpc。
- `apps/social/rpc/internal/logic/checkchatpermissionlogic.go`：当前记录friend_sql_mutual（初版为friend_sql_forward和friend_sql_reverse）。AreMutualFriends内的QueryRowCtx耗时包含拿连接、网络、服务执行和扫描，不是纯MySQL执行耗时。
- `apps/im/ws/internal/logic/sendmessage.go`：ChatLogModel.Insert整个调用记录mongo_insert；包括驱动等待/网络/写入响应，不是纯Mongo服务端执行时间。群聊不在本次计时范围。
- `docker-compose.yml`、`.env.example`：仅social-rpc、im-ws增加可选BAIYUN_CHAT_DIAGNOSTICS；默认false。

## 统计口径与开销

每次完成调用在对应短锁内更新计数、错误数、累计/最大耗时及一个桶，不保存逐条样本。后台每5秒切换窗口，分位计算和日志输出在锁外；初版4个、当前3个固定名称，不使用用户、会话或消息内容作为标签。每项直方图1ms一桶、10000ms以上为溢出桶；p95UpperMs/p99UpperMs是桶上界近似值，命中溢出桶时以窗口最大值作保守上界，并输出overflowSamples。不是精确排序分位，不应与工具精确分位直接作毫秒级差值。

输出Info级别JSON日志content为chat_diag_latency，字段含service/operation/windowStart/windowEnd/calls/errors/avgMs/p95UpperMs/p99UpperMs/maxMs/overflowSamples。窗口按调用完成时间归属，跨窗口和未完成调用不能逐窗直接一一对应；空窗calls=0时分位0不表示有零延迟调用。RPC errors为调用错误或nil响应，Allowed=false是正常业务拒绝；SQL ErrNotFound不记系统错误，Mongo非nil错误计入。日志不包含SQL原文、账号、消息、DSN、JWT或错误原文。

social-rpc每5秒从现有MysqlConn.RawDB().Stats()采集chat_diag_pool：maxOpenConnections/openConnections/inUse/idle为瞬时值，waitCountDelta/waitDurationDeltaMs是池累计值相对上次采样的差值，覆盖该池所有业务，不仅权限查询。等待时长为多请求累计，可超过5秒；开始采一次基线，退出输出尾窗。首次基线失败或累计值回退时，下一成功样本baselineReset=true、等待增量0，避免把历史等待冒充本窗口。池获取失败只输出chat_diag_pool_unavailable，不影响业务；失败后下次成功与上次成功作差，可能覆盖多个窗口。计时仍有小量开销，诊断关闭时不分配收集器/启动后台任务，原业务仍有time.Now调用开销。

## 服务器部署与复测（Linux）

上传上述业务源码、整个pkg/chatdiag和更新后的根docker-compose.yml，保留服务器正式YAML与.env中的真实凭据/内网端点。无需改SQL或正式YAML。在/data/baiyun的.env增加或修改唯一一条：

```dotenv
BAIYUN_CHAT_DIAGNOSTICS=true
```

不要用.env.example覆盖.env。确保两个服务日志级别允许info；高于info时本诊断不会出现在日志。先停止其他压测，重建会中断WS连接：

```bash
cd /data/baiyun
docker compose config --quiet
docker compose build social-rpc im-ws
docker compose up -d --no-deps social-rpc im-ws
docker compose logs --since 20s social-rpc im-ws | grep 'chat_diag_'
```

预期每5秒看到三种耗时operation（空闲calls=0）和social连接池。开启环境变量需要up重建容器，单纯restart不会应用新环境；代码变化也必须构建镜像。保留原/tmp/baiyun-burst-local.json为500账号、128字节、单burst 2000/s×30秒，其余配置不变，再执行：

```bash
cd /data/baiyun
started=$(date -Iseconds)
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-burst-local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis
docker compose logs --no-color --since "$started" social-rpc im-ws \
  | grep 'chat_diag_' > /tmp/baiyun-chat-diag.log
```

保留本轮report.json/resources.jsonl/generator.jsonl和/tmp/baiyun-chat-diag.log；UTC windowStart/windowEnd与report.stages.startedAt/elapsed对齐，仅分析burst窗口，不混入登录/历史核验负载。docker compose logs的服务前缀使整行不是纯JSON；提取前缀后才能直接JSON解析。

采完把.env变量改回false，执行docker compose up -d --no-deps social-rpc im-ws关闭诊断，无需重建镜像；会再次中断现有连接。诊断只写容器现有日志，无新增卷/迁移/独立中间件；日志轮转沿用部署设置，不长期无界保存。

## 判断与下一步

权限RPC高且SQL高：核对连接池等待、MySQL实际执行/锁等待，之后单独评估合并双向查询。RPC高但SQL低：排查RPC排队/网络/服务调度，不能相减两个P99推算网络时间。Mongo高：再看Mongo池/磁盘/写关注和调用超时。连接池等待增加不等于应该盲目扩池；CPU低也不能排除I/O等待。已有分页缓存不覆盖权限；若后续加关系缓存，必须单独实现好友变更失效及防旧值回填，不能缓存后默认放行。

## 验证

本轮工具包测试覆盖并发计数/窗口切换不丢样本、分位/溢出、关闭开关与退出；WS和social RPC现有回归及go vet、两个服务Windows/Linux构建通过。真实Docker/数据库诊断、同参数服务器性能与故障场景待用户部署验证；未声称2000条/秒已达标。


### 诊断开启后的2000条/秒四报告分析

- 实读用户report.json（runId20261021T113100Z-270d5d3f6bd1）、650行chat_diag日志、260条generator与66条resources。突发窗口UTC11:31:15.119～11:31:45.119（北京时间19:31:15～19:31:45），计划60000，实际46909（1563.62/s）、busy13091、generatorLate0，failed；全部确认/实收/250会话完整历史匹配，错误/超时/重复/断线/缺失0。ACK P95/P99 581.68/783.69ms。
- 四个operation各7个非空窗口的calls合计均46909，与消息总数吻合；包括覆盖窗口边界及排空尾窗。按calls加权平均：权限RPC252.018ms、正向SQL103.302ms、反向SQL100.011ms、Mongo Insert30.398ms；两SQL合计203.314ms。窗口P99不能加总/平均当全轮P99；各段按完成时间归窗，不能逐窗直接相减。
- 突发过程中6个池采样均max/open/inUse=64、idle=0，尾窗恢复inUse0/idle64；7个含负载窗口总WaitCount增量89699、WaitDuration累计7725563.914ms，平均每次发生等待约86.128ms。累计时长覆盖并发请求，可大于墙钟30秒；池为全social共用，不能无条件把每条等待精确归属该RPC。证据确认池等待显著、权限路径是主要耗时，不证明SQL纯执行203ms，也不证明扩池即可提高吞吐。
- 30个突发发压采样CPU最高36.71%单核、快照最高0.147ms，调度最大滞后10.739ms。8个突发资源样本MySQL最高95.97%、social87.63%、WS75.79%、Mongo45.41%（100%=单核）；不能用总机CPU尚余量认定无排队。与前轮1568.93/s相比本轮1563.62/s约-0.34%，单轮近似不能量化诊断开销。
- 核对当前friend唯一索引(user_id,friend_user_id)、模型两次直接QueryRowCtx；现有分页缓存不覆盖权限。下一步优先只合并双向权限查询为一次，保留双方均存在/参数/错误语义及权限检查先于保存，新增异常覆盖后同参复测，再决定关系缓存及好友变更失效。只读报告分析和文档记录，本轮未获业务修改授权，未调整SQL/池/缓存/超时、未执行服务器命令；Kafka不是当前优先项。

## P10-37：双向好友权限合并为一次SQL

已授权实施的唯一业务优化：`CheckChatPermission`不再两次FindOneByUserIdFriendUserId，直接复用已有自定义model方法 `AreMutualFriends(ctx, fromID, []int64{toID})`，无需改proto、生成代码、表结构或新增model接口。参考social friendlist逻辑沿用logic→model分层；参考使用GORM，本项目保留已有sqlx，复用当前群成员校验已经使用的查询，不照搬参考MQ/缓存。

以fromID=16/toID=17说明，实际参数化SQL为：

```sql
select count(*)
from friend f
join friend r
  on r.user_id = f.friend_user_id and r.friend_user_id = f.user_id
where f.user_id = ? and f.friend_user_id in (?)
```

参数依次16、17。自连接是将同一张表分别作为正向f和反向r；只有(16,17)与(17,16)同时存在才产生一条匹配。已有唯一索引uk_user_friend(user_id,friend_user_id)约束每个方向最多一条，count=1才允许；任一方向或双方都缺失返回false。参数仍检查ID>0且不能相同，数据库失败/超时/取消仍返回Internal和原脱敏提示，不默认放行。单SQL使用同一语句读视图，避免原来两个查询之间读到不同状态；不代表权限检查与后续Mongo写入跨数据库原子化，删好友与在途发送竞态并未实现强一致事务。

正常路径原每消息两次QueryRowCtx/取连接，现在一次；数据库内部仍需查找两个关系，不等于单次执行时间必然减半，也不保证吞吐翻倍。诊断social入口固定标签改为friend_sql_mutual；权限RPC/Mongo/池采样不变，不用forward/reverse名称混淆新旧数据，旧报告及上方历史结论保留其原口径。

新增`checkchatpermissionlogic_test.go`，通过真实model+sqlmock约束每个有效请求只有一次参数化自连接查询，覆盖允许/缺失、数据库错误/取消/超时及脱敏；另用关系模型替身覆盖仅正向/仅反向/都无/双向以及换向请求，非法/自身/nil请求不访问model。未在真实MySQL执行EXPLAIN或并发删除实验，sqlmock不验证优化器执行计划。

### 本轮部署和同参数复测

这次仅需上传`apps/social/rpc/social.go`与`apps/social/rpc/internal/logic/checkchatpermissionlogic.go`（或上传整个social/rpc目录但排除etc，测试文件可随代码上传）。`models/friendmodel.go`已有AreMutualFriends，不需修改；确保服务器已有当前项目版本。WS、Compose、环境和连接池保持上一轮。停止压测后在Linux执行：

```bash
cd /data/baiyun
docker compose build social-rpc
docker compose up -d --no-deps social-rpc
```

保持`.env`中BAIYUN_CHAT_DIAGNOSTICS=true，等待启动后确认social日志operation=friend_sql_mutual；再按上方原命令运行500账号/2000条每秒/30秒/128字节，保存三报告及诊断日志。比较实际写入、busy、ACK P95/P99、permission_rpc平均/窗口分位、friend_sql_mutual平均、池等待增量与资源；不得把两个旧P99相加当基线。当前无缓存、池上限不改，便于归因本次减少数据库往返的收益。

P10-37实际验证：WS/social全部目标Go回归、chatdiag测试、目标go vet及social-rpc Linux构建通过。未做race及服务器真实性能复测。


### 单SQL优化后服务器终端复测

- 用户终端新runId20261021T131352Z-6a86c57a782a，目录server-burst-20261021T131351Z-66a3ce；500账号、计划60000、统计V2。结束59370写入/确认/实收、最终缺口0，auditing后failed。按目标30秒估算1979条/秒、计划完成98.95%；相对上一诊断轮46909条增加26.56%。终端证据支持目标完成数明显改善，但未读取本轮report.json，不能确认真实elapsed、busy/generatorLate拆分、分位/错误/完整历史核验与单SQL指标是否实际生效。
- 待核对：用户提供新三报告及覆盖该轮窗口的chat_diag日志，确认余630未发原因、权限RPC/单SQL/池等待变化；不先加账号/扩池/缓存或Kafka。未修改业务配置或代跑服务器。


### 2026-10-22核对 单SQL复测四报告定量核对

- 实读用户提供server-burst-20261021T131351Z-66a3ce三报告和27602行chat_diag_mutual日志；仅选UTC2026-10-21 13:14:06.435～13:14:36.435（北京时间21:14:06～21:14:36）重叠7窗口，不把后续空闲时段混入。runId20261021T131352Z-6a86c57a782a，单burst2000/s×30秒/500账号/128字节，60000机会实际59370、busy630、generatorLate0、最大调度滞后17.093ms，实际1978.9866/s，failed原因是未发；全部确认/实收/历史匹配，250会话完整、重复/ID不符/业务错误/超时/断线/缺失0。
- ACK P95/P99 249.876/346.898ms，接收249.220/345.871ms，排空约0.0507秒。相比旧双SQL46909/1563.62每秒，吞吐提升26.56%、ACK P99降低55.74%。日志friend_sql_mutual生效，三种operation各59370次/错误0；按calls加权平均权限RPC64.501ms（原252.018）、单SQL20.076ms（原正反合计203.314）、Mongo26.647ms（原30.398）。窗口分位不能均值或加总成全轮分位。
- 池7窗口累计等待13529次（原89699）、累计等待314377.090ms（原7725563.914，降低95.93%），平均每次有等待23.237ms（原86.128）。6个运行中采样仅1次64连接全占，其余inUse2～39，尾窗0；全池统计不能精确归属单RPC，累计并发等待时长不是墙钟。
- 30个发压样本CPU最高41.16%单核、RSS最高88.50MiB、快照最高13.375ms，但调度滞后仍0；7个突发容器样本WS最高90.87%、social72.83%、MySQL69.42%、Mongo49.92%（单核100%），可用内存最低2065MiB。WS负载成为需关注线索，不能凭单核百分比认定瓶颈；RPC64.5ms与SQL20.1ms的均值差含网络/排队/序列化/调度等，未细分，不能说全是网络。
- 核对burst调度每时隙遍历所有senders，仅无空闲sender才记busy；630表示当时500条发送worker均被占用，不是仅轮到某一用户忙就跳过。上轮SQL优化有效，但严格2000/s全发目标仍未通过，不能写成零丢失60000或生产容量认证。
- 待执行：先同500账号/2000每秒30秒重复确认尾部阻塞是否可复现，并验证较低档长期稳定；若继续优化，分解RPC服务排队/端到端开销及WS处理/推送耗时，再决定权限缓存。保持当前SQL/池/开关口径，不盲扩池、加账号或引Kafka。本轮仅分析和同步记录，无业务变更/服务器执行。


### 2026-10-22 3000突发恢复四报告结论

- 实读新四文件runId20261021T232412Z-2fb25cb18536，500账号/128字节/超时10秒/drain60/audit100。基线100×10全部1000、ACK P99 7.275ms；突发3000×30计划90000，实际65436（2181.181/s），busy24564/late0，ACK P95/P99 357.595/460.345ms、接收356.719/459.961ms，错误/超时0。恢复0×30后持续500×30全部15000、ACK P99 8.318ms。总81436全确认/实收/250会话完整历史匹配、重复/错误/断线/缺失0；failed完全来自24564忙未发，不是已受理后丢失。
- 5秒诊断窗跨阶段，不能把重叠窗均值标为精确阶段均值。只取完整位于突发内的5窗：permission_rpc 54400次/加权平均130.090ms，friend_sql_mutual54480次/46.908ms，mongo_insert54586次/53.764ms，均错误0；SQL是RPC子段不可重复相加。全social池5窗等待34648次、累计1438318.258ms；各操作完成数不同不代表丢失。后续500阶段完整7非空窗每操作15000次：权限RPC平均1.256ms、SQL0.690ms、Mongo0.567ms，池等待0。
- 恢复首个采样（结束突发约0.374秒后）已无缺口，后续内部空窗无调用；这是采样上界不是精确排空耗时。report.recoverySeconds0.0502属于最终sustained结束后的排空，不能当突发恢复时间。突发30个发压样本CPU最高44.31%单核、快照最高0.131ms、调度最大滞后16.037ms、late0；8个资源样本WS最高92.79%、social81.47%、MySQL72.80%、Mongo54.42%单核口径，CPU仅辅助线索。
- 结论：同步权限RPC+保存+推送/确认链路在突发时限流、可恢复，权限RPC仍是主要测得耗时，Mongo也有延迟抬升但无写失败/持久化缺失，不能认定Mongo唯一瓶颈。现有500在途上限让24564未进入服务器，不能冒充队列积压。无需再试速率；Kafka可按学习与业务架构演进目标设计可靠受理/削峰，不能宣称已证明数据库过载必须Kafka。
- 待实施：后续可切换同步/Kafka链路，权限检查保留在可靠入队前，受理ACK与保存/投递状态分离；消费者持久化幂等、按会话分区/顺序、失败重试和提交offset语义、暂停恢复与重复消费核验后同106000场景对照，分别报告受理/保存/实收和积压排空。权限开销不会被Kafka消除，不能用入队ACK与原落库后ACK直接宣传同口径延迟提速。当前仅报告分析/文档，无业务/部署/协议变更或新服务器操作。
# 2026-10-22 同窗连接池分析补充

c7c6c4同窗social日志：friend_sql_mutual76053次、均75.26065ms、错误0；maxOpenConnections=64，多次inUse64/idle0。等待增量合计65984次、4054668.68ms，平均每等待事件61.449ms；等待事件约SQL调用86.76%，累计等待约SQL累计70.84%为聚合对照，非逐条精确分解。SQL测量包含取连接，不等于纯服务端执行；并发累计时间不是墙钟。WS permission_rpc均132.858ms，平均差57.597ms不能全归网络。

下一步先核对MySQL总连接余量，再以social池64→128做单项对照（待实现、未改池）；保留Mongo100条/10ms及原压测参数。不直接扩到256/512或盲改MySQL全局限制。若扩池收益有限或下游压力增加，再评估有好友变更失效机制的权限缓存。当前SQL源码已有联合唯一索引设计，真实服务器执行计划/索引尚待验证。

