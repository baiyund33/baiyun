# Kafka消息压测统计V3

消费实现更新：[批量同步提交](kafka-batch-commit.md)已完成本地验证，尚待同参数服务器复测。新kafka_commit调用数代表批次；Lag可包含已保存但暂未提交的位置，不能直接作为数据库积压。压测参数、受理/保存/实收口径未改。

## 范围与状态

2026-10-22用户授权代理直接修改压测工具。本次修改tools/ws-loadtest共享测量、突发调度/阶段报告/CLI/控制能力和Python包装器、Web压测配置与结果页及测试。没有修改正式Go服务、Kafka配置、服务器数据或运行中的压测引擎；没有运行真实消息压测。代码通过隔离模拟与构建，真实Kafka/Mongo验证仍待执行。

## 参考与差异

基于本项目apps/im/ws/internal/types/message.go、logic/publishmessage.go、mq/delivery.go的实际协议，复用原metrics.go的独立正文、身份校验、双端读取、burst.go的阶段/排空/历史核验。此前阅读的参考apps/task/mq/internal/handler/msgTransfer/msgChatTransfer.go用于理解先保存再推送，本工具不直接复制其协议。客户端只能观察受理/最终chat/接收通知，不把它们当作Broker内部Lag或Mongo执行耗时。

## 指标与协议

- serverMessage新增status字段，支持chat_publish_result/accepted与unknown，仅发送方身份、当前批次唯一正文、正确双方及合法ID通过后计数。
- accepted：首次受理确认数；acceptanceLatency：本机发送开始至受理响应到达的延迟。
- acknowledged/ackLatency：保持原含义，发送方收到chat/delivery=stored或forwarded的保存确认数及延迟；它还包含发送方通知前的在线推送开销，不是单独Mongo写耗时。
- received/receiveLatency：接收方独立读取同消息；forwarded不能替代received。
- acceptedPendingSave：已观察受理、尚未观察发送方最终保存确认的消息数。即使接收方已收到而发送方通知未到，也可能非零；不等于Kafka消费组Lag。
- publishUnknown：曾收到未知受理结果的独立消息数；unresolvedPublish：未知后还未观察到accepted、保存确认或实收的数量。后续证据可解决未知，历史计数不回减，不自动重发。
- duplicatePublish/duplicateAck/duplicateReceive：相同ID的重复通知，独立计数但不重复计吞吐或延迟样本；Kafka已观察或显式受理模式下，单纯重放不使报告失败。原同步模式未观察Kafka时仍沿用原重复帧失败规则。
- 所有受理/保存/实收必须共用同一个ID，不同测试正文不能复用ID；冲突计idMismatches且不采信冲突帧。历史重复数据库记录仍判失败。

最终通知可能早于受理响应，代码允许这两种顺序；受理观察延迟因此可能比保存通知延迟更大，不应以两项分位数相减推算排队时间。所有结果归属发送阶段，晚到时回填原阶段。

statisticsVersion=3，messages.messageStatisticsVersion=3。运行中只复制增量计数，结束时复制受理/保存/实收样本并在锁外精确排序，percentilesFinal=true。原资源采样格式不变。

## 发压等待模式与有界在途

burst配置新增可选字段：

```json
{
  "waitFor": "stored",
  "maxInFlight": 0
}
```

- waitFor省略或stored：与原闭环模型一致，每账号等待最终保存确认再发下一条；用于保持原对照口径。受理另计，不释放保存等待。
- waitFor=accepted：收到受理确认即可继续发；最终保存和实收仍独立跟踪、排空、核验。若同步服务器只返回最终chat，可用最终保存作为继续信号，但不会虚构accepted计数。unknown导致该发送者停止，不自动重试；若最终保存先到，则已有更强证据可继续。
- maxInFlight为0或省略沿用账号数，显式可设1～20000。受理模式把已派发且尚未观察最终保存确认的任务限制在该上限内；只有保存确认、明确业务拒绝或写失败释放相应名额。达到上限记stage.inFlightLimited，当前时隙不发出，不在工具内部无限排队。
- peakInFlight是工具在途峰值，包含派发尚未写出的短暂任务，不是Kafka队列长度。
- 计划消息总数最多300000（2026-10-23用户授权由初版200000扩展，见[3000/s×100秒](message-loadtest-3000x100.md)），总发送窗口仍最多1200秒；超预算拒绝，消息与审计失败判据不放宽。

每账号同时最多一条等待所选确认的写任务；已受理但未保存可有多条，但受全局上限约束。客户端请求没有请求ID，本工具用每条唯一的批次/账号/序号正文关联，不能据此宣称正式客户端断线重试已幂等。

报告依然严格：受理但未保存/未实收不能passed；busy、generatorLate或inFlightLimited代表目标未全部到达服务器，仍failed。未知结果后若完整保存/实收且其他检查全部通过，可以完成，不把历史未知次数当永久失败。百分位只含观察到的完成样本，必须同时检查未完成缺口。accepted模式中的ackTimeouts是等待受理或最终回退信号超时；最终保存缺口由missingAck和排空结果反映，不能和stored模式的超时口径混称。

## 文件职责

- tools/ws-loadtest/metrics.go：共享受理解析、唯一计数/ID约束、独立完成信号、历史未知解决与最终精确延迟；通用WS与突发共用。
- burst.go：阶段与时间序列受理统计、acceptedPendingSave、受理样本归属、可选受理等待、全局在途上限及严格完整性核验。
- burst_cli.go/main.go：明确输出受理、保存确认和实收。
- burst_dashboard.go：burst/status声明kafkaSupported=true，控制页据此启用新选项。
- server_burst.py：解析并展示等待模式与上限；仍只构建/运行共享Go引擎，不另写一套WS逻辑。无密码配置，资源/发压采样导出保持不变。
- burst.example.json：原小档对照，显式stored/0。
- burst.kafka.example.json：500账号、106000计划的本机直连示例，accepted/2000；必须已有账号/双向好友，ensureFriends=false。
- web/src/lib/burstLoadTest.ts、api/wsLoadtest.ts：新配置/报告/能力类型与校验。
- web/src/pages/MessageBurstPage.tsx、WsLoadTestPage.tsx：分开显示受理、最终保存和实收，旧报告缺指标显示—；原通用WS页仍等待保存，观察积压使用突发页。

## 本机更新与使用

确认无任务运行后，手动停止旧本机dashboard，在项目根目录PowerShell执行：

```powershell
go run ./tools/ws-loadtest -mode dashboard
```

刷新localhost:3000/loadtest/burst或点击重新连接，确认引擎支持Kafka统计V3。不要同时启动两个19090监听者。此次代理未重启原有服务。旧引擎不声明kafkaSupported时，前端阻止受理/自定义上限；旧stored默认请求省略新字段，旧报告仍可显示。

公平对比端到端结果时，保持账号、正文、阶段、timeout/drain和waitFor=stored不变，比较最终保存、实收、历史与资源。要单独观察Kafka削峰，再用accepted及明确的maxInFlight；受理吞吐不能直接和旧Mongo保存确认吞吐等同。先用小流量测试完整性，再尝试106000场景。

## 服务器脚本（Linux，待用户执行真实场景）

上传本次tools/ws-loadtest文件。旧临时配置可继续使用（默认stored）；不用更换或覆盖原基线。

```bash
cd /data/baiyun
# 只核对，不登录、不发送、不启动Go构建或资源采集
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.example.json --dry-run
```

示例为100条/秒10秒＋3000条/秒30秒＋0条/秒15秒＋500条/秒30秒，合计106000条，500账号。账号/已有好友和目标地址必须先按实际部署核实，当前Kafka开关仍未由本任务开启。真实执行需要用户明确运行：

```bash
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.example.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
```

此命令会真实保存消息；本轮未执行。密码交互输入，不写配置或命令行。默认脚本会构建最新引擎到临时目录；若用--engine必须自行更新二进制。仍保留report.json、resources.jsonl、generator.jsonl，并另取相同时间段诊断日志与Kafka UI消费组Lag。UI已受理缺口不代替Kafka真实Lag。

## 实际验证（2026-10-22）

### 用户服务器真实小流量验证

后续100条/秒档：500账号、accepted/在途2000、30秒计划3000条，用户终端写入/受理/保存确认/实收均3000、最终缺口与未知0、passed。报告目录server-burst-20261022T092007Z-0621f1，明细未读取。消费组中间一次采样Lag合计4，不视为全程峰值；结束三个分区CURRENT=END分别1108、942、1050，Lag均0，末尾合计3100比前轮100增加3000。未验证更高速率及故障恢复，不宣称Kafka优于同步链路。

2026-10-22用户运行独立/tmp/baiyun-kafka-smoke.json：20已有账号、10条/秒10秒共100条、waitFor=accepted、maxInFlight=100、ensureFriends=false。统计V3终端确认写入/受理/保存确认/实收均100，最终缺口、受理未知与未解决未知均0，结果passed。服务器报告目录为tools/ws-loadtest/results/server-burst-20261022T091819Z-9566f8；代理尚未读取该目录的三份报告，延迟分位与资源明细不作结论。

测试后用户查询baiyun-im-message-writer-v1，三个分区CURRENT-OFFSET与LOG-END-OFFSET分别40/40、30/30、30/30，Lag均0。该结果验证真实Kafka链路的小流量完整性和排空，不证明故障恢复、高可用或相对同步链路性能收益。此前“真实验证待执行”指本节之前的代码验收状态；后续大流量和故障场景仍待执行。

- gofmt已执行；Go完整默认工具测试通过（包含新Kafka模拟受理、最终先到、unknown恢复、缺保存失败、去重/冲突、阶段回填、上限、取消等），显式180秒长时测试默认跳过，未运行真实Kafka。
- go vet ./tools/ws-loadtest/...通过；GOOS=linux CGO_ENABLED=0按包构建通过，输出系统临时目录，未覆盖服务器或现有本机引擎。
- 本机CGO_ENABLED=0且无gcc，未执行race检测，不能称通过竞态检测。
- node --test web/tests/message-burst.test.cjs web/tests/ws-loadtest-control.test.cjs web/tests/chat-kafka.test.cjs：16项通过。
- web/tests/message-burst-kafka.e2e.cjs：无头Edge+运行时Playwright、模拟控制服务，实际填写accepted/2000、提交、密码清空与100受理/80保存/75实收分开展示通过。没有连接真实业务服务器。
- TypeScript检查通过，Vite生产打包临时目录通过（76模块），未覆盖web/dist。
- python3 -m unittest discover -s tools/ws-loadtest -p test_server_burst.py：7项通过；Kafka示例dry-run输出500账号/106000计划/accepted/2000，未构建/登录/发送。

构建和模拟通过不代表Kafka收益已经实测。正式消费者目前仍串行、推送尽力、退出/Windows处理及客户端请求关联存在既有边界，后续真实小流量、重放、重启和相同参数对照必须另行记录。


## 上传与重建范围澄清（P10-64）

本机dashboard重启只更新本机引擎，不会更新服务器。完整Kafka链路的正式后端源码如果尚未部署，需同步apps/im/ws、apps/im/models及go.mod/go.sum至/data/baiyun对应位置，保留服务器apps/im/ws/etc/im.yaml和.env等正式配置，不直接用本地示例覆盖。先保持Kafka.Enabled=false，在/data/baiyun执行docker compose up -d --no-deps --build im-ws，然后docker compose logs --since 2m --tail 80 im-ws。只restart不会重新编译源码；此次相关正式服务重建范围为im-ws，不要求因工具改动重建数据库或Kafka。

服务器工具tools/ws-loadtest需单独上传；server_burst.py默认每次临时构建新引擎，非容器部署；--engine使用旧预编译文件时必须更换。若访问公网聊天/控制页面，前端需在本地web执行npm run build并上传web/dist内全部内容到实际站点根（现有文档为/data/nginx/html3），无需仅因静态文件更新重启Nginx。此前代理打包只到临时目录，web/dist未自动更新。正式Kafka开启与真实小流量验收仍待用户操作，本轮未远程执行。
