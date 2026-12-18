# 同一WS进程内按分区并行消费

## 目标与状态

批量提交后的317c00诊断显示，30677条消息中Mongo保存占三段约77.9%，单循环仍逐条等待保存和推送。本次在同一im-ws进程内增加三个串行工作队列，让当前主题的分区0/1/2并行处理。不新增消费者组、WS实例、数据库或缓存；保留稳定ID、幂等保存、保存后推送与批量同步提交。实现和本地验证完成，服务器性能、真实重平衡/故障恢复验证待执行，不承诺三倍吞吐或超越原同步链路。

## 参考与依赖核对

阅读参考`apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go`，沿用保存后推送的业务顺序，不复制其逐消息正文日志。核对kafka-go v0.4.51 reader.go：FetchMessage手动拉取、CommitMessages通过提交请求通道同步等待且位置按分区管理。本项目只有一个分发者FetchMessage，工作者只提交各自处理成功的位置。复用现有ServiceContext的Mongo模型、connection.Manager（RWMutex和独立结果切片）及Client写锁，不各建在线登记表。

## 文件职责与流程

- `apps/im/ws/internal/mq/consumer.go`：依赖初始化、saveMessage校验/保存/推送和诊断方法；旧串行Run已移出，不存在两套运行入口。
- `partition_consumer.go`：新的Run、单分发者、三个工作队列、独立计时器与提交批次、取消协调及等待清理。
- `commit_batch.go`：沿用50条/100ms批量位置记录，每个工作者独占自己的实例。
- `consumer_task.go`：沿用取消→等待Run结束→Close Reader的退出顺序，错误通过Errors和Stop返回。
- `apps/im/ws/im.go`：原诊断注册增加kafka_dispatch_wait。
- `partition_consumer_test.go`：并行推进、同分区顺序、有界背压、失败停止、提交前缀及退出测试；旧批量/诊断测试改为直接验证串行工作队列。

```text
同一Kafka Reader
  单分发者FetchMessage
    partition % 3
      队列0（256条）→ 串行校验/保存/推送 → 自己的批量同步提交
      队列1（256条）→ 串行校验/保存/推送 → 自己的批量同步提交
      队列2（256条）→ 串行校验/保存/推送 → 自己的批量同步提交
```

工作者数3、每队列容量256是代码常量，不新增YAML字段。当前主题3分区分别对应一条队列；更多分区时按模共享这三个工作者，不自动无限创建goroutine。应用队列最多768条，另有各工作者正在处理和分发者手持的消息；这不是整个Reader内部预取的总容量。

队列满时分发者等待，等待可取消，不丢队列消息、不无界排队。单分发者可能因热点分区队列满而暂时阻塞后续分发，这是当前有界实现的取舍，不声称所有分区完全互不影响。不新增每消息goroutine。同分区始终进入同一FIFO队列且由一个工作者处理，其他分区可同时保存和推送。会话保持同分区还依赖生产者Key=ConversationID及主题分区映射；本次不改变主题分区数。

## 提交与故障边界

每个工作者处理成功后才加入自己的批次。Reader.CommitInterval仍为0，50条或首条完成后100ms触发同步提交；空闲队列有独立计时器，不依赖新消息到来。提交期间该队列暂停处理，其他队列可继续。每个分区只由同一工作者推进，不以其他分区的完成或全局最大offset代替。

任一处理/提交错误先取消全局工作上下文，停止分发和其他队列，再尝试提交已完成前缀。失败消息、尚未处理的排队消息、被取消的处理中消息不会加入批次；同分区后面的消息不能越过失败位置。提交失败不重复defer提交；成功保存但未确认提交的消息可在重启后重放，Mongo幂等和前端同ID合并仍必要。

Run等待三个工作者完成有界尾批提交后返回，ConsumerTask才关闭Reader；尾批上下文脱离父取消但最多5秒，错误不会静默忽略。关闭队列不意味着停机继续消费全部队列：正常取消也会停止开始新任务，未处理部分由Kafka重新投递。此处理不等于整体WS已停止受理或实现跨实例路由，既有退出窗口和真实重平衡边界仍需验证。

## 诊断口径

原kafka_fetch/mongo_save/forward/commit继续使用5秒Collector，新增kafka_dispatch_wait统计Fetch成功后等待写入工作队列的耗时；计数可能多于最终处理数，因为取消时会有未处理排队消息。正常取消产生的分发/拉取错误样本不能直接当业务故障。

Mongo和推送累计耗时现在可能跨三个工作者重叠，不能再按单循环将它们相加后倒数推算整机吞吐；均值按calls加权，每窗分位不拼接为全程精确分位。提交调用按批次，Lag可包含已保存但暂未提交的位置。Fetch空闲长等待仍不用于判断稳定Broker耗时。kafka_dispatch_wait高且保存慢说明队列背压，不等于数据库服务端CPU已满。

## 上传与服务器复测

前一轮批量版本已部署时，只需上传这三个业务文件至`/data/baiyun`对应路径（测试可一并上传）：

```text
apps/im/ws/im.go
apps/im/ws/internal/mq/consumer.go
apps/im/ws/internal/mq/partition_consumer.go
```

新增partition_consumer.go不能遗漏；服务器应继续保留已部署的commit_batch.go、consumer_task.go等完整mq目录。保留正式etc/im.yaml/.env、Kafka.Enabled=true、主题3分区及原消费组，无需改Broker/网络/YAML或重建其他服务。

无其他压测、当前消息已排空后执行，重建会断开已有WS：

```bash
cd /data/baiyun
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build im-ws
docker exec im-ws printenv BAIYUN_CHAT_DIAGNOSTICS
docker compose logs --since 1m --tail 100 im-ws
```

保持上轮项目内配置（避免/tmp文件丢失），同一终端：

```bash
started=$(date -Iseconds)
diag_file="/tmp/baiyun-kafka-partition-diag-$(date -u +%Y%m%dT%H%M%SZ).log"
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker compose logs --no-color --since "$started" im-ws \
  | grep 'chat_diag_latency' > "$diag_file"
printf '诊断日志：%s\n' "$diag_file"
docker exec kafka /opt/bitnami/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server kafka:9092 --describe --group baiyun-im-message-writer-v1
```

500账号、3000条/秒30秒、accepted、在途2000均保持不变；保留三报告、诊断日志、运行及结束Lag。比较上一轮30677/90000、保存P99约3467.19ms和未发分类，不只比较受理。必要时先用20账号/100消息小流量确认完整链路，再跑该档，不以单测代替实测。

回退恢复consumer.go、im.go及partition_consumer.go的匹配版本，避免旧Run与新文件同时存在造成重复定义，再重建im-ws；保留消费组位置和数据，不重置offset或删除卷作为默认回退。

## 本地验证与限制

### 用户服务器首轮同参数报告

对应诊断已补齐：38990条保存/推送，896次提交，错误全0。保存累计71.023秒/每调用平均1.82157ms（批量串行约0.74680ms），推送13.074秒/0.33531ms；提交累计2.4785秒，折每消息0.06357ms，已经不是此前逐消息提交的主要开销。分发等待累计30.304秒，平均0.77723ms，稳定完整窗口约0.72～0.87ms，说明分发者被有界队列背压。Fetch的24.298秒单次长等待是空闲，稳定约0.003～0.005ms。

并发后保存/推送调用整体变慢，不能只凭占比认定Mongo服务端执行已满；计时包含驱动池/网络/调度/响应，且三个工作者累计耗时可重叠。现有日志未按分区输出工作分布，也没有驱动池、命令或磁盘等待证据。下一步先核对容器CPU配额与绑核，再决定是否增加数据库侧诊断；不凭当前数据直接追加工作者、分区或无界队列。

2026-10-22的0d5025三报告与批量串行317c00采用相同500账号/3000条每秒30秒/accepted/在途2000：完成量30677→38990（本次对照增加27.10%），写入窗口速率1022.56→1299.64条每秒，保存确认P99为3467.19→2837.69ms（下降18.16%），排空1.359→1.056秒。38990条均完成受理/保存/实收/历史匹配，250会话完整，无错误或重复。

90000目标仍未达：50938次在途限制、72次账号忙未发、调度丢弃0，结果failed，不将写速当稳定保存吞吐或称已超过旧同步1800/s。本轮新增队列诊断及消费组Lag尚待用户提供，不能仅凭报告认定剩余瓶颈或并行工作分布。

2026-10-22已运行gofmt。`go test ./apps/im/ws/... ./pkg/chatdiag/... -count=1`通过（mq6.082s、logic6.245s、connection1.772s、chatdiag1.369s）。五个新并发场景及ConsumerTask停止场景重复5轮通过（4.726s），旧批次及诊断失败边界测试仍通过；并行测试用阻塞与通知验证其他分区进展，而不是只验证最终计数。

`go vet`同包通过；Linux amd64 CGO0构建通过至系统临时目录。当前环境CGO_ENABLED=0、未找到gcc/clang，未执行race检测。真实Kafka/Mongo、重平衡、断网、强杀恢复及服务器吞吐仍待用户验证，不宣称生产可靠性或固定倍数收益。
