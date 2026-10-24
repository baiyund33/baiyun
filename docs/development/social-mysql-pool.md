# Social RPC MySQL最大连接数配置

后续已实现[独立好友权限缓存](friend-permission-cache.md)，保留池128/SQL成功日志关闭作为单项对照基线；本地测试通过、默认关闭，部署与真实收益仍待用户验证。旧段落“权限缓存未实现”保留为当时状态，不再代表当前源码。

## 目标与范围

线上im.friend已确认uk_user_friend唯一索引(user_id,friend_user_id)。真实双向好友同一SQL的EXPLAIN ANALYZE为Aggregate actual0.00427～0.00475ms/rows1和Rows fetched before execution/rows1，符合常量唯一键提前解析，没有大扫描证据。该节点时间不包含全部查询生命周期，不能用其代替完整SQL/RPC或压测期时延。索引核对阶段完成，下一候选是减少高频权限重复查询的独立缓存；失效与故障边界需单独实现，尚未开始。

### 逐条SQL成功日志单项对照（2026-10-22）

3a2f72后续诊断确认成功Info计数0，SQL/RPC各77165次且错误0。SQL平均48.7819ms（之前69.4494），权限RPC120.698ms（之前140.7609）；等待32495次、累计938147.405ms、每等待28.8705ms（之前42894次/2014692.517ms/46.9691ms）。仍有池128全部占用，关闭输出减少开销但未使3000/s达标。Mongo批量1799次平均11.3124ms、约42.89消息每批，分发等待均0.001607ms，不继续扩大批量或连接数。下一步先只读验证线上friend联合索引/计划，源码索引不等于线上已有；确认后再做具备好友变更失效机制的权限缓存，需明确失效失败边界，不直接把列表best-effort TTL用于授权缓存。

3a2f72三报告已读：原500账号/3000条每秒30秒/accepted/2000、池128和Mongo100/10不变，77165条写/受理/保存/实收/历史匹配且消息错误0；busy12835、在途限制/调度丢弃0，90000目标未达。实际写2572.11/s较开启成功日志时2432.26提高5.75%；保存确认P99从492.03降430.72ms、受理P99从396.46降352.71ms，排空0.101秒。仅单轮结果，尚缺成功日志0计数及双方分段诊断，不能将全部变化归日志。历史250会话全截断，匹配本轮全部不等于完整重复审计。下一步先读已导出诊断，无需立即再发压，不扩大池/批量。

用户确认128轮权限SQL成功Info72963条，接近72968次实际查询。授权后已修改`apps/social/rpc/social.go`：引入sqlx，在conf.MustLoad之后、NewServiceContext之前调用sqlx.DisableStmtLog，仅关闭本进程普通SQL成功输出，保留慢查询、错误与chat_diag_latency/chat_diag_pool；不改全局日志等级、池128、SQL或压测参数。实际go-zero1.10.3此开关只设logSql=false，保留慢日志，仍可能有SQL格式化等开销，不承诺消除全部封装成本。

代理已执行gofmt及`go test ./apps/social/rpc/...`通过（相关测试cached，入口编译通过），未部署或发压。用户仅上传social.go后，诊断true build/up social-rpc；继续原500账号/3000条每秒30秒/accepted/2000/Mongo100条10ms对照，保存三报告和双方诊断。同窗普通权限SQL成功Info应为0，慢/错误仍可出现；零匹配grep退出1是正常无匹配，不代表业务失败。关闭日志后的性能收益待验证。

128双侧诊断已读：SQL/RPC各72968次且无错。SQL均69.449ms（64池75.261），池等待42894次、累计2014692.52ms、均46.969ms（旧65984次、61.449ms），多次128占满；等待减少却未改善吞吐，权限RPC均升至140.761ms（旧132.858ms），不能直接用RPC与SQL差值认定网络慢。Mongo1930批均9.867ms，分发入队等待均0.00382ms，未指向消费队列主要背压。Fetch单次1386秒含两轮间空闲，不是Broker服务时间。

源码检查新增候选：本地social未调用sqlx.DisableStmtLog，go-zero1.10.3默认每SQL成功Info，finish日志在scanner/rows释放之前，可能增加处理及持有连接时间。下一步先核对服务器同窗权限SQL Info计数，再关闭普通成功日志（保留慢/错）单项对照；暂保持128以控制变量，不继续增大池，不提前宣称该候选是唯一瓶颈或已有收益。权限缓存仍需独立失效正确性设计，未实现。

最新128真实对照37fb4d三报告已读：原500账号/3000条每秒30秒/accepted/2000/WS100条10ms，72968条写入/受理/保存/实收/历史匹配且消息错误0，busy17032、在途限制0、调度丢弃0、峰在途1158，90000目标未达。实际写2432.26/s较64池2535.00/s下降4.06%，保存确认P99从511.50降492.03ms、受理P99为396.46ms，单轮未见吞吐收益，不能断言扩池必然退化。MySQL采样CPU均由76.94%升88.30%（一核口径），并非4核整机耗尽；缺同窗SQL/池及WS诊断，下一步先导出UTC12:51:30～12:52:30日志，不继续扩大连接数或修改其他变量。历史250会话全截断，已匹配本轮全部消息不等于完整重复审计。

本次将social-rpc共享SQL连接池的最大打开连接数配置化，默认64，服务器单项对照设置128。不是修改MySQL全局max_connections，不增加新连接池，不调整空闲连接数、连接生命周期、SQL语义、缓存、Kafka或WS配置。已实现本地检查，服务器128的收益待实测。

依据c7c6c4同窗：76053次friend_sql_mutual平均75.26ms，social池maxOpen64、多次inUse64/idle0，等待65984次，平均每等待事件61.45ms。WS权限RPC平均132.86ms；池等待是明确排查点，但扩池不保证提升，可能将压力转移到MySQL。

MySQL实际8.0.33，总上限151、max_user_connections0、当时连接2/运行2、历史峰值81。social128给其他客户端理论剩23名额，空闲快照不保证高峰余量；不默认提高数据库全局限制。

## 文件、参考与调用

- `apps/social/rpc/internal/config/config.go`：Mysql.MaxOpenConns，go-zero配置缺省64。
- `apps/social/rpc/internal/svc/servicecontext.go`：先验证正数，NewMysql后取RawDB并SetMaxOpenConns；模型和既有诊断复用同一对象。
- `apps/social/rpc/etc/social.example.yaml`：示例64，实际服务器手动设置128，不覆盖正式DataSource。

已阅读参考项目`apps/social/rpc/internal/svc/servicecontext.go`，沿用依赖在ServiceContext初始化的分层。参考通过CacheService封装，本项目已有sqlx/模型/诊断，直接复用现有SqlConn。实际go-zero1.10.3 sqlmanager默认open/idle均64，本次只覆盖open。RawDB取得底层池不等于已完成数据库连接验证，真实查询仍需部署后验证。

配置加载 → NewServiceContext → 校验MaxOpenConns大于0 → 创建ReadCache → NewMysql → RawDB → SetMaxOpenConns → 向好友模型/群模型及诊断共享。RawDB失败时关闭已创建ReadCache再终止初始化；非正数拒绝启动，避免database/sql将其视为不限连接。

## 本地验证与服务器部署

代理已执行gofmt及`go test ./apps/social/rpc/...`通过（config4.525s、logic6.648s、models1.937s），`go vet ./apps/social/rpc/...`通过。未操作服务器数据库、重建容器或发压，未进行race或真实连接池128采样。

Linux amd64 CGO_ENABLED=0构建social-rpc通过，产物位于系统临时目录baiyun-social-pool-0b08560bd6f24e7fa40529a9b3fbfec7。此为本地交叉编译，不等于服务器已部署。

上传两个生产Go文件：config/config.go和svc/servicecontext.go（均在apps/social/rpc/internal）。示例仅作说明，不把本地正式YAML覆盖到服务器。服务器已有`apps/social/rpc/etc/social.yaml`的Mysql段增加字段并保留DataSource：

```yaml
Mysql:
  # 原有DataSource保留
  MaxOpenConns: 128
```

Ubuntu在/data/baiyun执行：

```bash
BAIYUN_CHAT_DIAGNOSTICS=true docker compose up -d --no-deps --build social-rpc
docker exec social-rpc printenv BAIYUN_CHAT_DIAGNOSTICS
```

等待至少一个5秒汇总后：

```bash
docker logs --since 1m social-rpc 2>&1 | grep 'chat_diag_pool' | tail -n 3
```

预期maxOpenConnections=128；openConnections是当前实际建立数，不必立即128。不要只看挂载文件，必须检查运行中的池指标。WS保留Enabled=true、MongoBatchSize100/MongoBatchWaitMs10和现有诊断，不重新创建WS或改MySQL基础容器。

原500账号/3000条每秒30秒/accepted/在途2000单项对照：

```bash
started=$(date -Iseconds)
tag=$(date -u +%Y%m%dT%H%M%SZ)
python3 tools/ws-loadtest/server_burst.py \
  --config tools/ws-loadtest/burst.kafka.3000.local.json \
  --confirm-write --observe \
  --containers im-ws social-rpc user-rpc mongodb mysql redis kafka
docker logs --since "$started" im-ws 2>&1 \
  | grep 'chat_diag_latency' > "/tmp/baiyun-ws-pool128-$tag.log"
docker logs --since "$started" social-rpc 2>&1 \
  | grep -E 'chat_diag_latency|chat_diag_pool' > "/tmp/baiyun-social-pool128-$tag.log"
printf '日志标签：%s\n' "$tag"
```

保存report/resources/generator三报告及两个同窗日志。比较actualWrites、busy/在途未发、权限RPC、friend_sql_mutual、pool等待次数/时长、错误、延迟和资源；诊断本身只汇总5秒窗口，不能用不同P99相减。若出现连接数不足、超时增加或下游执行变慢，停止进一步提速，回到64再重新创建social-rpc加载配置。回退仅改MaxOpenConns=64并带诊断环境强制重新创建该容器，不重置消费位置、删除数据库或修改Kafka。

本轮未引入权限缓存。若扩池收益不足，再评估带好友变更失效机制的权限缓存，不能为提高压测数字跳过权限检查。历史扫描超过100页截断仍是独立待处理问题，不将本轮消息均找到等同全面重复审计完成。
