# Kafka消费者批量同步提交

当前实现已进一步支持[同进程按分区并行消费](kafka-partition-consumer.md)：每个串行工作队列独占批次和计时器，仍50条/100ms同步提交。下文单循环和Fetch截止时间是批量提交初版记录；最新由独立工作队列计时器处理空闲尾批，真实收益待新复测。

## 目标与当前状态

首轮诊断19915条消息中，同步提交累计14.954秒，占保存/推送/提交三段约46.7%。本次将逐条提交改为应用层批量同步提交，减少提交往返，保留单循环保存与推送。代码已实现，本地隔离测试、vet与Linux构建通过；真实收益待服务器同参数复测。不是批量写Mongo，不是并行消费，不是Kafka自动异步提交。

## 参考与知识点

已阅读参考项目`apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go`，沿用保存后推送流程。本次提交机制以实际依赖kafka-go v0.4.51的reader.go（FetchMessage/CommitMessages）为依据：消费组每分区只保存一个位置，提交较高位置会覆盖此前位置。因此只有串行处理成功后才能记录该分区位置，不能为尚未处理的消息提交。FetchMessage支持上下文截止时间，可在空闲时返回以触发尾批提交。

ReaderConfig.CommitInterval仍为0，每次CommitMessages仍同步等待结果；批量聚合在本项目内部完成。重放仍使用事件稳定ID和InsertIfAbsent，重复在线通知由客户端按ID合并。未获得提交确认时可能再次消费，不宣称exactly-once。

## 文件与处理流程

- `apps/im/ws/internal/mq/commit_batch.go`：固定阈值50条/100ms，按topic和partition保存最高已完成位置，只保存位置、不持有正文。成功提交后清空。
- `consumer.go`：串行Fetch→saveMessage→加入批次；每轮检查条数/时间，批量同步提交；空闲Fetch的截止时间为当前批次的提交时间。业务/拉取失败退出前只提交此前成功前缀，失败消息不加入。
- `consumer_task.go`：Stop先取消并等待Run处理已完成尾批，再Close Reader；保存Run错误，通过Errors及Stop暴露尾批提交失败，避免主动取消掩盖错误。
- `commit_batch_test.go`与`consumer_diagnostics_test.go`：批次、各分区位置、低流量/持续流量时间触发、错误边界、取消和关闭顺序测试。

阈值是代码常量consumerCommitBatchSize=50、consumerCommitInterval=100ms，不新增YAML字段。计时从本批首条处理成功开始；执行中操作不会在100ms时被强行打断，因此100ms是触发间隔而非提交完成硬上限。保存/推送和提交仍各自沿用5秒操作超时。

## 错误、退出与顺序

1. 保存及推送均成功才加入批次；校验失败/保存失败/推送错误时不记录该条位置，不继续处理后面的消息。
2. 退出前可以提交失败之前的成功前缀；不会跨过失败位置，同一分区后续消息尚未执行。不同分区分别记录位置，不用一条消息代替全部分区。
3. 提交失败或结果未知立即停止，不在退出defer中重复提交；已保存但未提交的消息允许重放，不自动跳过。
4. 正常取消时不再取新消息，使用脱离父取消但最长5秒的上下文尝试提交已完成尾批。Reader保持打开直到Run退出；提交期间取消也等待这次有界同步调用返回。若强杀或提交失败，重启后可能重放。
5. Stop保持sync.Once，可重复调用；尾批失败返回错误并上报，不能将其当普通取消静默忽略。该清理不等于整个WS服务已实现优雅停止受理，既有故障退出行为仍存在。

只使用一个消费循环，不引入每消息goroutine；当前同一分区处理顺序沿用Reader交付顺序。变更后重放窗口比逐条提交更大，消息不能被当成只处理一次。

## 诊断口径变化

沿用[四段诊断](kafka-consumer-diagnostics.md)。kafka_commit.calls现在代表提交批次数，avgMs/分位代表每次批量提交耗时，不能直接与旧版每消息提交的平均值比较。应比较提交总耗时（各窗calls×avgMs累加）、处理条数、保存/实收吞吐及端到端延迟；时间窗边界可能错开。

为提交尾批而主动到期的空闲Fetch不计错误，也不计kafka_fetch样本；真正拉取错误和取消仍沿用诊断口径。Lag包含故意暂缓提交的已处理消息，不等于未保存消息；最终等待尾批提交后再查看Lag是否归零。accepted受理速率仍不能代替保存/实收能力。

## 上传、部署与验证（服务器Linux）

上传以下三个业务文件到`/data/baiyun`对应目录，缺少新文件会编译失败：

```text
apps/im/ws/internal/mq/consumer.go
apps/im/ws/internal/mq/consumer_task.go
apps/im/ws/internal/mq/commit_batch.go
```

测试文件可一并上传。保留已部署的诊断入口im.go、pkg/chatdiag、服务器YAML/.env、Kafka开关及其他依赖配置。本次不改主题、消费组、Mongo、网络、前端或压测参数，无需重建其他容器。没有运行任务且当前已排空时执行：

```bash
cd /data/baiyun
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build im-ws
docker exec im-ws printenv BAIYUN_CHAT_DIAGNOSTICS
docker compose logs --since 1m --tail 80 im-ws
```

重建会使原WS断开并重新加入消费组。只restart不会编译新源码。

同一终端执行原配置，不修改速率或在途上限：

```bash
started=$(date -Iseconds)
diag_file="/tmp/baiyun-kafka-batch-diag-$(date -u +%Y%m%dT%H%M%SZ).log"
python3 tools/ws-loadtest/server_burst.py \
  --config /tmp/baiyun-kafka-3000.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker compose logs --no-color --since "$started" im-ws \
  | grep 'chat_diag_latency' > "$diag_file"
printf '诊断日志：%s\n' "$diag_file"
docker exec kafka /opt/bitnami/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server kafka:9092 --describe --group baiyun-im-message-writer-v1
```

保存三报告与本轮诊断日志，另在运行中采样Lag。比较旧版19915/90000、保存P99约4905.78ms以及未发分类，不能预先保证新版达到3000条/秒。回退需恢复上述三个文件的匹配版本并重建im-ws，保留数据、消费组位置和幂等逻辑，不删卷或重置offset作为默认回退。

## 本地验证

### 用户服务器首轮报告对照

对应批量诊断已补齐：30677条保存/推送、617次提交且错误全0，平均每批约49.72条。提交累计0.918秒，折算每消息0.02991ms，对比旧0.75088ms约下降96%；每批均1.487ms不能与旧每条均值直接比较。Mongo保存累计22.910秒/每条0.74680ms、推送5.587秒/0.18213ms；三段中保存约77.9%、推送19.0%、提交3.1%。Fetch单次148.805秒来自空闲等待，不是稳定消费耗时；正常窗口均约0.017～0.023ms。

结论是批量机制生效，剩余主要限制为单循环串行保存/推送，不证明Mongo服务端已达极限。后续候选为同一WS进程内按分区有界串行处理，保留同分区顺序和共享连接登记表，并按已完成位置提交；尚未实现或验证，不直接启多个WS实例代替。无需继续扩大提交批次追求表面吞吐。

2026-10-22用户317c00三报告与优化前0958a1采用相同500账号/3000条每秒30秒/accepted/在途2000参数：实际写入并最终受理/保存/实收/历史匹配从19915增至30677，写入窗口速率663.83→1022.56条每秒（本次对照增54.04%，不作为稳定保存吞吐）。保存确认P95为4517.86→3267.28ms，P99为4905.78→3467.19ms，排空2.939→1.359秒。250会话历史完整，无重复/缺失/ID错误；目标90000仍未达，59240次在途限制、83次账号忙未发、调度丢弃0，结果仍failed。

尚缺本轮四段诊断和消费组Lag，不能把提交批次数/剩余保存耗时当成已确认。下一步读取本轮日志再决定分区并行，不凭实际写速断言Kafka超过原同步稳定1800条每秒。本结果是单次前后对照，非重复统计或长期容量。

2026-10-22：gofmt完成；go test ./apps/im/ws/... ./pkg/chatdiag/... -count=1通过（mq4.531s、logic6.798s、chatdiag0.795s）。批量测试覆盖50条阈值/跨分区最高位置及7条尾批、无新消息时超时提交、持续流量时间触发、处理失败/取消不跨过失败位置、提交失败停止且不重试、退出先提交再关闭及尾批错误上报、多topic位置隔离。此前六个诊断场景同步适配。

go vet同包通过；Linux/amd64、CGO_ENABLED=0构建通过，产物写系统临时目录。未执行race、真实Kafka/Mongo故障注入或服务器压测；这些测试不代替真实重平衡/断网/强杀后的恢复验证。
