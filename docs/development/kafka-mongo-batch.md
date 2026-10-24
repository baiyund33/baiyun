# Kafka同分区有界批量Mongo保存

## 当前范围与参考

最新诊断active日志确认：完整导出窗口含前一段流量，按本轮12:28:05～12:28:40统计，permission/fetch/dispatch/forward均76053次。Mongo批量保存1964批、平均10.0948ms，约38.72条/批，摊每消息0.26069ms；insert命令1964均5.85675ms、pool均0.015105ms；forward均0.36993ms、commit1576批均6.75135ms（摊每消息0.13990ms），dispatch均0.001956ms，全错误0。permission RPC平均132.858ms，是下一受理前排查重点；Mongo批次调用不包括收集等待，摊每消息不是该条端到端延迟。下一步导出同轮social-rpc SQL与连接池指标，不能直接判定MySQL执行慢/盲加池或再增批量；待验证具体排队位置。

最新真实复测c7c6c4：用户新进程12:26:35Z启动并输出size100/wait10ms，报告kafkaObserved=true。原500账号/3000条每秒30秒/accepted/2000，76053条写入/受理/保存确认/实收/历史匹配，未知和消息错误均0；90000未达，13947条因账号忙未发、在途限制和调度丢弃均0，峰在途1027。实际写/窗口2535.00条每秒，相对noinfo逐条版1412.50提高79.48%；保存确认P99从2486.85降511.50ms、受理P99为432.39ms、排空0.152秒。单轮同参数观察，不宣称已稳定3000/s。Mongo发送窗CPU均由前轮38.97%降至8.75%（一核口径），下一候选为入口受理前RPC/发布等待，需新诊断日志。250会话全截断，但本轮76053条均找到，不等于完整重复审计。暂不跳6000或直接扩大批量。

此前321d1a后续日志已确认mongo_insert67962次、kafka各指标包括save_batch均0，表明该轮处理是同步路径；容器挂载文件true不能替代启动时生效状态。本轮启动及Kafka受理均已确认，无需继续修改开关。

后续321d1a仍未观察到Kafka协议：accepted0/kafkaObserved=false，Kafka发送窗CPU均0.597%；67962条写/最终确认/实收/历史匹配，但90000目标未达（busy22038），仅7会话完整扫描、243截断。不能用2265.36/s或P99=466.40ms宣称批量收益；先核对服务器运行配置，不继续盲重跑。auditPages=100已达工具当前上限，不能仅改为200解决审计；截断不等于本轮丢失，仍需后续完善完整核验。

用户d30352复测不能作为批量Kafka验收：配置虽waitFor=accepted，但报告kafkaObserved=false、accepted=0、受理样本0，Kafka发送窗口CPU均约0.66%；66441条写/最终确认/实收/历史匹配，busy23559，目标90000未达。历史249会话完整、1截断，不能认定完整重复核验。先检查容器实际/app/etc/im.yaml的Kafka.Enabled和启动批量行/本轮kafka_mongo_save_batch；若服务器被本地Enabled=false覆盖，仅恢复true、保留地址凭据并诊断true强制重建im-ws加载配置，然后原3000/s再测。未确认前不比较为批量性能收益或跳6000/s；代理未修改服务器开关。

2026-10-22：已经实现，真实服务器性能和故障恢复待验证。上一轮逐条保存42375条，保存均1.5384ms、命令均1.2846ms、池checkout均0.0057ms，暂不加连接池。本次将同分区Mongo写入合批，保持生产受理语义、三个分区worker、共享在线连接Manager和安全消费位置提交。

已阅读参考项目`apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go`，借鉴先保存再推送流程。参考逐条保存且消费时创建ID，本项目继续使用事件稳定ID、重复内容核对，增加有界合批和失败停止，不复制逐条正文输出。驱动方法依据本地go-zero1.10.3 mon.InsertMany和Mongo driver/v2 2.8.0，未另起Mongo连接或修改生成模型。

## 文件与调用流程

- `apps/im/models/chatlogmodel.go`：模型接口新增InsertBatchIfAbsent。
- `apps/im/models/chatlog_batch.go`：有序InsertMany、确认检查、纯重复键的幂等回退。
- `apps/im/ws/internal/config/config.go`：两个Kafka配置字段。
- `apps/im/ws/internal/mq/consumer.go`：参数校验、依赖批量能力检查、复用decodeChatRecord。
- `apps/im/ws/internal/mq/mongo_batch.go`：按数量/时间/分区边界收集，整批落库后有序推送。
- `apps/im/ws/internal/mq/partition_consumer.go`：串行worker调用收集和保存，完成每条后才能加入commitBatch。
- `apps/im/ws/im.go`：注册kafka_mongo_save_batch，并输出非敏感批量配置。
- 模型和MQ各自新增`chatlog_batch_test.go`、`mongo_batch_test.go`覆盖失败边界。

`Run → dispatchPartitions → runPartitionQueue → collectMongoBatch → saveMessageBatch → InsertBatchIfAbsent → InsertMany → 按原序forwardMessage → commitBatch.add → CommitMessages`。

每个worker最多持有队列256条、活动批次MongoBatchSize条及跨分区待处理1条；Reader自身预取不包含在此数内。批次不跨topic/partition，即使未来多个分区按取模映射到同worker也保留边界。等待时间从取出首条开始，不包含此前队列排队/数据库/推送时间。队列持续可读时也主动检查到期，避免只依赖timer的select竞争。

## 配置与正确性

正式服务器`apps/im/ws/etc/im.yaml`的现有Kafka段增加：

```yaml
  MongoBatchSize: 100
  MongoBatchWaitMs: 10
```

默认100条/10ms；允许1～1000条和1～1000ms，0按默认归一化，负值或超界启用时拒绝启动。MongoBatchSize=1恢复逐条保存路径。条数只是上限，10ms内不足100条也会保存；加大条数不保证提升，每批实际数量可用正常窗口forward调用数/save_batch调用数辅助估算。

正常新消息一次有序InsertMany，检查Acknowledged及InsertedIDs数量；只在完整确认后将准备副本回填，不提前更改调用方。部分写入可能已有前缀落库，但整批不推送、不推进消费位置；消费者停止，重放使用稳定ID核对。只有无写关注错误、写错误全为11000的BulkWriteException进入逐条InsertIfAbsent回退，核对原内容并补写后缀；不同内容冲突会停止，已有已读/时间字段不覆盖。普通错误、网络未知、写关注失败不自动重试或冒充成功。

整批确认后按分区序逐条推送；只在该条保存和推送都成功后加入已完成位置。推送/提交失败停止，不越过未完成消息。保持50条/100ms的offset批量策略，批次内部达到提交阈值也可提交成功前缀。部分已保存未推送消息留待重放；推送和offset非原子，仍可能重复通知，不承诺exactly-once。

正常低流量由10ms到期刷新；队列正常关闭会处理不足一批的尾部。取消/故障时不使用脱离取消的上下文强写尚未完成的批次，保留未提交位置供下次重放，只沿用原逻辑提交已经保存且推送完成的尾部。保存/推送整批共用5秒上下文，offset提交仍单独最多5秒。

## 诊断与验证

`kafka_mongo_save_batch`：每次模型批量调用的完整耗时，包含重复核对回退，calls是批数，不是消息数。`kafka_mongo_save`只在逐条模式出现，批量启用后为0正常。`mongo_command_insert`同样是驱动insert命令数，InsertMany也触发insert，但异常回退/驱动拆分/重试可改变比例，不能当消息数。其余permission_rpc、kafka_forward、kafka_commit、pool等保持。5秒窗口不同事件边界可能不同，使用完整一轮总数分析，不对各段P99相减。

本地gofmt完成；模型/WS/IM RPC/chatdiag测试全通过，新批量测试覆盖数量、空闲期限、跨分区边界、取消、完整/不完整确认、纯重复重放与冲突、普通/写关注错误、失败不推送、不越过提交、短尾批及跨分区并行。首次测试发现测试代码错误地解码已去正文的commit位置，修正测试后通过。真实Mongo部分写入、Kafka重平衡/断网和进程崩溃尚未实测，不把隔离测试描述为故障验收。

实际代理验证：`go test ./apps/im/models/... ./apps/im/ws/... ./apps/im/rpc/... ./pkg/chatdiag/...`通过（新增MQ最后一次6.869s）；`go test ./apps/im/ws/internal/mq -run TestMongoBatch -count=5`通过6.789s；`go vet ./apps/im/models/... ./apps/im/ws/... ./pkg/chatdiag/...`通过；GOOS=linux GOARCH=amd64 CGO_ENABLED=0的WS构建通过，临时产物baiyun-mongo-batch-23e99035a3074ef286210d838939ce79。工具使用C:/Program Files/Go/bin下可执行文件。未执行race（当前CGO_ENABLED=0），未操作服务器或实际写入数据库。

## 部署及快速摸高

上传上方七个生产Go文件；新增测试可一并同步，但不要用本地正式YAML覆盖服务器凭据和Enabled。接口增加需模型文件与消费源码一起上传。两个YAML示例已补字段；已有服务器YAML不加也按默认100/10运行。

Ubuntu服务器，仅重建WS：

```bash
cd /data/baiyun
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build im-ws
docker compose logs --tail 60 im-ws
```

确认启动出现`Kafka Mongo batch: size=100 wait=10ms`，保留Kafka Enabled=true及原连接配置，不重建Broker/Mongo、不重置消费位置。停止其他负载、前轮排空后，先原参数500账号/3000条每秒30秒/accepted/在途2000对照：

```bash
started=$(date -Iseconds)
diag_file="/tmp/baiyun-mongo-batch-diag-$(date -u +%Y%m%dT%H%M%SZ).log"
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker compose logs --no-color --since "$started" im-ws \
  | grep 'chat_diag_latency' > "$diag_file"
printf '诊断日志：%s\n' "$diag_file"
```

收到三报告与诊断后判断目标、最终保存/实收/历史、未知/重复、延迟、排空、Lag及资源。若90000条完整且延迟/恢复可接受，可直接跳6000条每秒30秒（180000，低于当前200000条限制）建立新配置，不覆盖对照：

```bash
python3 - <<'PY'
import json
from pathlib import Path
p = Path('tools/ws-loadtest/burst.kafka.3000.local.json')
c = json.loads(p.read_text(encoding='utf-8'))
c['phases'] = [{'name': 'burst', 'rate': 6000, 'seconds': 30}]
out = p.with_name('burst.kafka.6000.local.json')
out.write_text(json.dumps(c, ensure_ascii=False, indent=2), encoding='utf-8')
print(out, '500账号应保持；6000条/秒 × 30秒 = 180000条')
PY
```

然后将压测命令的config替换为新路径，重新记录started/诊断和Lag。不要同时改账号数、在途上限与批量，否则失去归因。若需要探测大批次，在保持压测参数不变的另一轮把服务器Kafka段改为MongoBatchSize=500、MongoBatchWaitMs=20；通过`BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --force-recreate im-ws`重新加载配置（先确认镜像已有新代码）。20ms只限制合批等待，不是端到端延迟保证。总在途上限2000仍可能影响已发目标，目标未达不等同Kafka Broker极限。

回退先使用MongoBatchSize=1重建容器加载配置，保留Topic/GroupID/卷与未提交消息；若撤销源码需成组回退七个文件再build，不执行down -v或offset reset。批量减少数据库往返，但不能保证超过旧同步基线；最终对比需相同数据、资源、配置及指标口径。
