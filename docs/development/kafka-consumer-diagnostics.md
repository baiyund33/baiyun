# Kafka消费者分段耗时诊断

后续拆分：[Mongo驱动池/命令监控适配](mongo-driver-diagnostics.md)已接入WS首次初始化并注册指标，适配测试由用户验证；新接入测试及服务器部署待完成。既有kafka_mongo_save日志仍是整体耗时，尚无真实驱动拆分数据。

新增[同进程分区并行](kafka-partition-consumer.md)后，加入kafka_dispatch_wait队列等待指标，保存/推送累计时间可跨工作者重叠，不能再按单循环倒数推算整机吞吐；下文四段数据仍为对应旧版本实测。

当前状态更新：已完成[批量同步提交](kafka-batch-commit.md)代码与本地验证，服务器性能复测待执行。下文逐条提交及其诊断数据为优化前基线；新kafka_commit的calls/延迟是每批调用，不能视为每条消息提交开销。

## 目标与实现

分析500账号、3000条/秒30秒测试的消费背压。仅测量，保持串行Fetch→saveMessage（校验、InsertIfAbsent、forwardMessage）→逐条同步Commit，原有超时与错误停止行为不变，不提高在途上限。尚未进行服务器诊断复测，不宣称吞吐提升。

已阅读参考项目`apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go`，借鉴保存后推送顺序；本项目保留稳定事件ID、幂等保存和手动提交，不复制逐消息正文打印或消费时新生成ID。复用现有`pkg/chatdiag/collector.go`，不新增中间件、端口或依赖。

文件职责：

- `apps/im/ws/internal/mq/consumer.go`：四段计时，SetDiagnostics在Run前注入；抽取最小reader接口供隔离测试，实际仍为原kafka.Reader。
- `apps/im/ws/im.go`：注册四个新指标、消费前注入，消费退出后停止统计。
- `apps/im/ws/internal/mq/consumer_diagnostics_test.go`：无外部依赖的成功/保存失败/推送取消/提交失败/非法事件/关闭诊断测试。
- `pkg/chatdiag/collector.go`：已有5秒汇总及固定容量直方图，本次未修改。

## 指标口径

| operation | 测量边界与限制 |
| --- | --- |
| kafka_fetch | 完整FetchMessage，含空闲等待和首次分区分配/重平衡，不是纯Broker耗时 |
| kafka_mongo_save | 完整InsertIfAbsent，含池/网络/响应，重复消息还会读回核对，不是纯Insert执行 |
| kafka_forward | 完整forwardMessage，含编码及接收/发送双方通知；离线跳过或个别坏连接被忽略时不一定计错误 |
| kafka_commit | 完整CommitMessages，当前CommitInterval=0，含同步提交等待 |

沿用BAIYUN_CHAT_DIAGNOSTICS=true（默认false）。content=chat_diag_latency、service=im-ws，包含operation、UTC窗口起止、calls/errors/avgMs/p95UpperMs/p99UpperMs/maxMs/overflowSamples。每5秒每指标一条，退出输出尾窗；不记录消息正文、身份、令牌或原始错误。非nil返回计errors，所以停止时Fetch取消可能有一个错误样本，不应自动判成消费故障。

每次只短锁更新计数/直方图，窗口切换、分位扫描和日志在锁外。分位为1ms桶上界，超过10秒的桶用窗口最大值保守估计；平均耗时不取整，便于分析亚毫秒开销。按操作完成时间归属窗口，未完成不计入，calls=0的分位0不表示零延迟；不同阶段分位不能直接相加/相减。发送窗口外的空闲Fetch和首次分区分配不纳入稳定消费瓶颈比较。关闭诊断没有额外后台任务，仍有time.Now及nil检查的小量开销。

## 上传与部署（Linux）

上传修改后的`apps/im/ws/im.go`与`apps/im/ws/internal/mq/consumer.go`至`/data/baiyun`对应位置，测试可一并上传。服务器需已有`pkg/chatdiag`，此前未完整同步则上传该目录。保留服务器YAML/.env、Kafka开关和正式凭据。现有Compose已传入诊断环境变量，无需改YAML或网络。

确认无压测/未排空任务后执行（重建会断开现有WS）：

```bash
cd /data/baiyun
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build im-ws
docker exec im-ws printenv BAIYUN_CHAT_DIAGNOSTICS
docker compose logs --since 1m --tail 100 im-ws | grep 'chat_diag_latency'
```

环境应为true，等待5秒后查看四个新指标，空窗calls=0正常。仅restart不能编译新源码。前缀环境变量仅作用于本次Compose；后续重建需继续前缀或保留.env设置，restart保留当前容器环境。无需重建Kafka/Mongo或其他业务服务。

## 同参数复测与采集

沿用已有`/tmp/baiyun-kafka-3000.json`，同一终端执行：

```bash
cd /data/baiyun
started=$(date -Iseconds)
diag_file="/tmp/baiyun-kafka-consumer-diag-$(date -u +%Y%m%dT%H%M%SZ).log"
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-kafka-3000.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker compose logs --no-color --since "$started" im-ws \
  | grep 'chat_diag_latency' > "$diag_file"
printf '诊断日志：%s\n' "$diag_file"
```

保存新report.json/resources.jsonl/generator.jsonl及诊断日志。导出只选诊断汇总，避免混入HTTP Authorization。运行中和结束后按[Kafka压测说明](kafka-message-loadtest.md)查询消费组Lag。只在非空发送窗口比较平均耗时、分位与错误，再决定提交/分区并行策略；不能提前提交未完成消息，不能无序并发破坏会话顺序。本次不改变这些策略。

## 验证与限制

### 首轮真实分段结果（2026-10-22）

用户日志对应0958a1报告，四段各19915调用、错误均0。保存累计13.666秒/加权均0.686ms、推送3.392秒/0.170ms、同步提交14.954秒/0.751ms。三段串行累计32.011秒、每条约1.607ms；提交占约46.7%、保存42.7%、推送10.6%。提交和串行保存共同限制消费，不支持Mongo已满的结论。permission_rpc平均15.115ms属于可并发生产请求，不能加到单消费循环每条耗时。

Fetch累计29.199秒主要来自一次29.147秒的空闲/启动等待。选09:51:17.813～09:51:42.813Z五个完整发送窗口，四段均15345样本：Fetch平均0.00262ms、Mongo0.68134ms、推送0.17451ms、提交0.73338ms。排除空闲后，拉取不是主要等待。每窗分位不当成全程精确分位。

建议下一步先实现有界批量同步提交，保持串行处理和按分区只提交完成的位置，覆盖空闲/退出尾批、错误停止及重放；收益必须同参数复测。本节只分析，不修改提交策略。

本地验证命令与结果同步至[当日任务](../tasks/2026-10-22.md)。隔离测试不访问真实Kafka/Mongo；服务器四段耗时和性能结果待用户执行，不将代码测试当性能验证。未配置CGO/GCC时不声称race通过。

2026-10-22实测：适用Go文件gofmt完成；`go test ./apps/im/ws/... ./pkg/chatdiag/...`通过（mq 6.199s，logic 5.975s，chatdiag 1.316s），新增六个隔离场景全部通过；`go vet ./apps/im/ws/... ./pkg/chatdiag/...`通过；GOOS=linux GOARCH=amd64 CGO_ENABLED=0的`go build ./apps/im/ws`通过，产物写系统临时目录，未覆盖工作区或部署服务器。未执行race、真实Kafka/Mongo或负载测试。
