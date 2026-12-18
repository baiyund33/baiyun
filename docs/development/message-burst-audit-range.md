# 消息突发压测：按本轮范围核验历史

## 服务器实测记录（2026-10-22）

后续完整三报告已读取：actualWrites2998.114/s，受理P99 90.729ms、保存135.652ms、实收135.469ms、排空0.050859秒；消息错误/未知/逆序及发压调度丢弃0，busy54为唯一失败项。没有持续待确认/待接收增长，峰在途590。7资源样本MySQL CPU均0.50%、WS98.91%（一核口径），发压均56.77%峰67.17%、快照峰0.241ms。足以记录接近3000档和本轮审计通过，不能称严格90000全发/稳定极限。缺本轮权限诊断不能断定缓存错误0或54忙的确切根因；下一档可按既有摸高目标单独6000/s30秒180000并保持其他参数和采样，不是已实测结果。

用户提供server-burst-20261022T144126Z-d2aa58终端及报告摘要：scope=after-preflight-id，250会话全部complete且boundaryReached250；共2000页、90196条扫描（89946本轮消息+250旧边界），matched89946；截断/查询错/重复/未找到/未核实/ID异常均0。证明本次范围核验在服务器实际生效，不再受旧压测历史100页截断影响。

本轮计划90000，busy54未发，实际89946条全部受理/保存确认/实收；调度滞后丢弃、在途限制、写错和ACK超时均0，所以总体仍failed，不应删除严格判定。尚未读取完整三报告/本轮诊断，不推断忙的根因、P99或资源。上文记录不扩展成全历史或长期可靠性保证。

## 目标与范围

旧版auditBurst一直翻到会话末尾。反复复用同一批账号后，当前消息已全部找到，仍因旧记录超过100页而truncated。本次只改压测工具及前端解释，不改HTTP/RPC协议、数据库、索引、正式服务或发送参数；保留hasFailures对截断/错误/缺失/重复/ID不一致的判错。

## 参考与调用流程

已阅读参考项目easy-im-master/go-im/apps/im/rpc/internal/logic/getchatloglogic.go和apps/im/model/chatlogmodel.go。参考支持按消息ID或时间段查询，本项目现有GET /api/im/messages/:friendUserId仅支持beforeId/limit，故不照搬参考协议，不新增绕过鉴权的压测查询入口。依据本项目apps/im/rpc/internal/logic/listchathistorylogic.go及apps/im/models/chatlogmodel.go的_id倒序/排他beforeId契约实现。

runBurst → 全部登录/好友检查 → audit_baseline → captureBurstAuditBounds → 原WS握手/发送/排空 → auditBurst → 原最终判定。

1. auditPages>0时，发压前每好友对查询limit=1，记录最新历史ID为afterId，空会话记录空边界。最多min(setupConcurrency,10)并行，此准备阶段不计发送窗口。
2. 边界准备失败/分页异常则不发送消息，报告audit.errors=1，错误说明脱敏。auditPages=0保持关闭核验，不新增准备查询。
3. 发压后仍走原鉴权历史API，每页50条，从最新倒序扫描。遇到ID<=afterId即完成该会话本轮范围，不再翻更老的页。空边界必须翻到hasMore=false。边界记录被删除时，遇到更老ID或自然结束同样完成范围。
4. 只对本轮随机runId前缀且在预期写入集合中的正文按发送/接收身份计数；校验历史ID与受理/保存/接收ID一致。
5. 即使全部预期消息已找到，也继续到边界或自然末尾，以发现后续页的重复正文。页面上限仍100，未达边界即truncated，未扫描到的消息记unresolved，不当成永久丢失。
6. 校验每页消息ID合法、严格倒序/小于上页游标、属于对应双方，hasMore的nextCursor必须为本页末条ID。无效响应记errors，不能以空页或重复游标假完成。
7. 观测记录一次复制后立即释放消息锁，分组、逐会话核验及HTTP请求放锁外，避免原来每会话遍历全部观测记录。

## 文件与报告

- tools/ws-loadtest/burst.go：新增准备阶段和只读边界依赖，保留原发送/失败规则。
- tools/ws-loadtest/burst_audit.go：边界采集、页校验、本轮范围扫描与原完整性计数。
- tools/ws-loadtest/burst_audit_test.go、burst_test.go：真实分页契约模拟、边界/异常回归。
- web/src/lib/burstLoadTest.ts、pages/MessageBurstPage.tsx：可选新字段兼容旧报告；新版显示“本轮范围完成/未找到”，不称全会话完整扫描。

新audit字段：scope="after-preflight-id"，ranges包含userId/peerId/afterId/capturedAt，pagesScanned为实际核验请求数，recordsScanned包含遇到的旧边界记录，boundaryReached为遇到非空旧边界的会话数。自然末尾也可complete，所以boundaryReached不必等于complete。边界准备请求不计入pagesScanned。旧报告无scope继续使用旧文案。

complete表示本轮扫描范围完成；matched/notFound/ackNotFound/duplicates/idMismatches等限于该范围。已有90000条全找到但truncated的旧报告不会被回写成passed，必须新版重新执行。

## 边界与限制

- 依赖当前单WS生产端生成ObjectID和现有ID倒序分页；准备期之前的数据ID应早于新生成ID。观察到本轮已知受理/确认/实收ID<=旧边界时直接errors，不能假通过。服务时钟回拨、多进程任意ID生成、手工写入旧ID、跨时钟迁移等不属于此工具的完整顺序保证；需要专门的服务端批次过滤/快照接口后再支持。
- 不是Mongo事务快照，也不证明核验完成之后不会再有延迟写入/重复。按排空结束后查询时可见数据判断；回放、故障恢复、并发好友变更需另行验收。
- 不关闭严格审计、不删除旧消息、不自动提高页数。其他同时进行的压测/业务也可能在新范围插入记录、消耗页预算，因此复测不要叠加其他负载。
- 正常情况下90000条/250会话约360条/会话，只需约8页即可遇到旧边界；这是估计，不是服务器实测结果或硬性请求数保证。

## 上传和复测

服务器只需同步两个生产工具文件，保持目录：tools/ws-loadtest/burst.go（修改）、tools/ws-loadtest/burst_audit.go（新增）。可一起上传两个测试文件后go test ./tools/ws-loadtest/...。不要只传burst.go，否则缺少新类型/函数而编译失败。

Python包装器未改，默认每次go build同目录全部Go文件；不使用旧--engine二进制。不需要重建im-ws/social-rpc或改业务YAML/Compose。使用浏览器看板时另同步上述两前端源码并重启本机Go dashboard；前端构建沿现有流程。

Ubuntu在/data/baiyun执行原参数：

```bash
started=$(date -Iseconds)
tag=$(date -u +%Y%m%dT%H%M%SZ)
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker logs --since "$started" im-ws 2>&1 \
  | grep 'chat_diag_latency' > "/tmp/baiyun-ws-range-$tag.log"
docker logs --since "$started" social-rpc 2>&1 \
  | grep -E 'chat_diag_latency|chat_diag_pool|chat_permission_cache_stats' \
  > "/tmp/baiyun-social-range-$tag.log"
```

保留report.json/resources.jsonl/generator.jsonl和两日志。目标：scope正确、250会话complete、truncated/errors/notFound/unresolved/duplicates/ID不一致0，90000写入/受理/保存/实收/历史匹配及未发/调度/错误一并核对。未运行服务器新版，不能提前标通过。
