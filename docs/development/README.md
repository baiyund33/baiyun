# 学习与开发文档

- [HY-11 黑曜商城与 Pinia](heiyao-frontend.md) 已在本地通过构建、业务回归与多尺寸浏览器验证。

- [HY-09 迁移与验证](heiyao-migration.md) 已完成隔离演练，生产保留原账号、关系和消息，商品等业务从空表开始。

- [HY-08 模拟交易与站内消息](heiyao-trade.md)（本地已通过）黑曜单站登录、商品占用、锁券核销、交付、超时及订单通知。

- [黑曜游戏账号商品迁移](heiyao-account.md)（已实现并本地验证）商品 RPC、HTTP、白云登录、搜索收藏、Vue 市场。桌面数据仅用于演练。
- [黑曜营销与优惠试算](heiyao-promotion.md)（本地已通过）活动管理、并发领券、兑换、券包和单商品试算。
- [商品咨询与白云 IM](heiyao-inquiry.md)（本地已通过）站内收发、历史、会话权限和屏蔽。

- [PostgreSQL数据访问迁移](postgresql-migration.md)：保留go-zero分层，改造5表CRUD/事务/RETURNING/唯一冲突，提供保留ID的数据复制工具；本地真实PG通过，服务器上线待执行。

- [白云IM简历项目经历](代码理解/白云IM-简历项目经历.md)：整合HTTP缓存、Mongo索引、Kafka消息链路、权限缓存及压测诊断五项，附实测口径；原素材笔记保留。

- [3000条/秒持续100秒压测](message-loadtest-3000x100.md)：工具有界预算30万、steady时长参数和前后端校验同步；本地回归通过，服务器真实新一轮待执行。

- [Kafka接入前后消息压测对照](kafka-performance-comparison.md)：同步1800/s100秒与当前2500/s60秒已通过档位、摸高未达结果及综合优化归因；不是Kafka单项A/B或生产极限。

- [好友权限缓存降级治理与恢复验收](friend-permission-cache-recovery.md)：有界Redis池、单请求恢复探测与脱敏分类；提供同参数、持续运行、共享Redis短暂停顿验收脚本，本地通过、服务器待测。

- [压测本轮范围历史核验](message-burst-audit-range.md)：发压前按会话取边界，发压后停止翻旧历史；保留截断/重复/缺失/分页异常判定，服务器新版复测待执行。

- [好友权限缓存与写围栏](friend-permission-cache.md)：独立默认关闭，双向失效/并发回源/版本回填保护及故障回查；服务器3000/s30秒90000全齐，范围审计新版复测、好友变更/故障验收待完成。

- Social权限SQL成功日志对照：已在入口关闭普通成功输出，保留慢/错与汇总，本地测试通过；部署/复测见[连接池与日志对照](social-mysql-pool.md)。

- [Social RPC MySQL最大连接数配置](social-mysql-pool.md)：默认64、服务器128单项对照；本地测试/vet通过，真实池及性能待验证。

- [Kafka同分区有界批量Mongo保存](kafka-mongo-batch.md)：默认100条/10ms、可配置、部分失败及重放处理；本地测试通过，真实服务器同参数性能与故障验证待执行。

- [Mongo驱动池与命令诊断适配](mongo-driver-diagnostics.md)：适配与隔离测试已由用户验证，现已接WS首次Client初始化；新接入测试、部署和真实采样待用户完成。

- [同一WS进程按分区并行消费](kafka-partition-consumer.md)：单分发者、3个有界串行队列、分区独立批量提交及错误取消；本地测试/构建通过，服务器同参数复测待执行。

- [Kafka消费者批量同步提交](kafka-batch-commit.md)：50条或100ms触发，按分区提交成功前缀、退出尾批及错误停止；本地测试/构建通过，服务器同参数性能复测待执行。

- [Kafka消费者分段耗时诊断](kafka-consumer-diagnostics.md)：复用5秒汇总，测量拉取、幂等保存、在线推送和同步提交；保持消费行为，服务器复测待执行。

- [Kafka聊天生产者接入学习](kafka-chat-producer.md)：生产者/事件/消费者/幂等保存/单聊分支及通知代码已存在，真实链路待验证，保持关闭。
- [Kafka聊天前端状态适配](kafka-chat-frontend.md)：已实现受理与最终状态、ID合并及历史证据处理；19项单测/回归和8个浏览器模拟场景、类型及打包通过，真实Kafka联调待完成；压测工具见下方V3。
- [Kafka消息压测统计V3](kafka-message-loadtest.md)：已实现受理/保存/实收独立统计、受理模式与有界在途，Go测试/vet/Linux构建、16项前端与7项Python测试及浏览器模拟通过；真实Kafka联调和对照仍待用户执行。

- [聊天链路分段诊断](chat-path-diagnostics.md)：聊天分段耗时、MySQL连接池等待、5秒有界汇总；权限校验已复用单SQL双向查询，默认关闭，本机测试通过、服务器复测待执行。

- [消息突发、持续负载与恢复压测](message-burst-loadtest.md)：独立Go定速场景、阶段预设、忙未发出/调度滞后、晚确认/接收/历史核验，统计V2轻量采样及发压CPU/内存/GC诊断；[前端与服务器脚本运行](../../tools/ws-loadtest/BURST.md)。不修改正式消息链路、不引入Kafka。

- [WS登录与握手失败诊断](ws-setup-diagnostics.md)：在线模式全量分类计数、HTTP状态/系统码、最多50条脱敏样本及旧报告提示；已模拟验证，本机引擎更新，真实复测待用户。

- [WS在线压测并发登录与建连](ws-parallel-setup.md)：已实现有界worker、全局间隔、取消清理和阶段指标；本机新版引擎就绪，6000连接真实复测待用户。

- [服务器多账号压测脚本](http-server-multi-loadtest.md)：Python标准库+wrk，100账号/20,30,50并发各120秒；用户本机直连实测最高3768.76QPS、P99 31.63ms，累计1225966响应全部2xx，长期容量待验证。[服务器命令](../../tools/http-loadtest/README.md)。

- [HTTP多账号压测界面](http-multi-account-loadtest.md)：独立身份轮询、默认wsbench0001～0100、粘贴/导入清单、统一密码及登录/覆盖统计；新版引擎已替换并确认能力就绪，刷新可用，未发真实多账号负载。

- [好友列表从约100到3000 QPS复盘](http-performance-100-to-3000.md)：记录独立压测、双RPC数据库改内网、共享网络、Redis整页缓存、配置故障恢复、公网带宽排查与服务器wrk本机对照；附实际数据、命令及结论边界。用户实测本机50并发/120秒3120.59QPS，公网约850，非全IM容量。

- [Redis缓存分阶段学习](redis-cache/README.md)：六章按整体调用、配置初始化、读取与键、写后失效、并发故障、验证复盘讲解实际代码，附例子与自测答案；代码默认关闭，服务器缓存验收待执行。

- [好友列表Redis缓存](redis-friend-cache.md)：整页旁路缓存、好友/昵称版本失效、同键回源合并和Redis故障降级；默认关闭，模拟验证，服务器启用待用户。[部署步骤](../deploy/redis.md)。

- [WS消息压测页面](ws-loadtest-page.md)：本地/loadtest/ws配置Go引擎独立账号/连接，配对或集中发送、自动准备、确认/实收/延迟/断线与导出；模拟检查通过，真实服务器负载待用户启动。[控制服务运行](../deploy/ws-loadtest-control.md)。

- [Go直连HTTP逐档压测](http-go-loadtest.md)：/loadtest使用本机Go直连服务器、逐档并发、分段耗时和报告，服务器资源单独采集；原[浏览器对照工具](http-loadtest-page.md)移至/loadtest/browser。

- [后端Dockerfile与Compose](backend-container-build.md)：7个服务部署文件已补齐，YAML/路径/端口/依赖静态检查通过；Docker构建与服务器发布待执行。[服务器步骤](../deploy/backend-compose.md)。

- [P8单聊持久化已读/未读](im-read-state.md)：Model/RPC/API及前端可见消息报告已接入，真实验收待办；[前端文件和双账号测试步骤](web-read-state.md)。

- [100个用户与17集中聊天](ws-loadtest-hub.md)：独立PowerShell入口自动创建账号和100对好友，再集中发送；目标正常登录校验，101条连接核对实收。模拟/构建/脚本参数验证通过，真实运行待用户。

- [WS单聊压测](ws-loadtest.md)：已实现Go工具，-users控制数量，默认all自动准备账号/好友再压测，保留prepare/run分阶段模式，包含确认/实收/延迟报告。本地模拟HTTP/WS、100客户端测试、vet及构建通过；真实容量和竞态检测待验证。[运行命令](../../tools/ws-loadtest/README.md)。

- [服务端单聊会话列表](im-conversations.md)：RPC/HTTP已构建启动，JWT路由无令牌401通过；前端分页接入、类型/构建与17项模拟测试通过。真实账号查询、滚动及聚合性能待验证；[前端文件与验收](web-conversations.md)。

- [IM模块老师讲解式学习资料](临时/README.md)：2026-10-14按实际源码整理，涵盖模块总览、WS逐文件、Mongo/API/RPC历史查询与前端无限滚动，建议按1至4顺序阅读。

- 2026-10-14：[聊天历史无限滚动](web-chat.md)前端已接入HTTP游标查询，类型/打包通过，实际运行与滚动验证待用户。

- [IM消息存储](im-message-storage.md)：Mongo配置接入指导阶段，部署/Model/持久化仍待执行。

- [前端在线单聊](web-chat.md)：聊天界面与WS已接入，类型和打包通过，真实双账号联调待用户确认。

当前直接开发 go-zero 用户服务：先理解正式 `user.proto`，再通过 goctl 生成并实现 RPC，之后补 HTTP API。

| 顺序 | 文档 | 状态 |
| --- | --- | --- |
| 00 | [day01 基础命令](<baiyun/day01 基础命令.md>) | 已补充 go mod init；现有模块名为 baiyun |
| 01 | [proto 与原生 gRPC 教程](01-proto-grpc.md) | 早期学习资料；其中 `examples/grpc-ping` 路线已停用，不作为本项目开发步骤 |
| 02 | [用户 RPC 服务骨架](user-rpc.md) | 骨架和 Ping 逻辑已存在；最终成功调用待确认 |
| 03 | [用户 API 调用 RPC](user-api.md) | API 骨架和调用代码已存在；HTTP 联调待验证 |
| 04 | [用户注册与登录](user-auth.md) | 注册登录、JWT 签发和本人权限代码已存在；完整运行验证待确认 |
| 06 | [JWT 与请求 context](<baiyun/day09 JWT与请求context.md>) | 初学者说明，已核对实际中间件与 context 传递；运行验证待确认 |
| 05 | [Web 前端用户认证与桌面界面](web-auth.md) | 桌面布局、申请处理、好友/通知无限滚动与已加载好友过滤已接入；构建和模拟浏览器检查通过，真实联调待验证 |
| 07 | [单向删除好友与重新申请](social-friend-delete.md) | 前后端已接入，Go回归测试/构建及模拟UI通过，本机前后端已运行；真实数据库删除重加待验证 |
| 08 | [IM WebSocket服务](im-websocket.md) | JSON解析/校验及错误恢复、心跳22项真实检查通过；超限1006与好友转发待完善 |

教程中的代码块是待练习示例，不表示仓库已实现相应服务。实际开发后，应在对应文档补充文件位置、使用版本和实测结果。

进度入口：[会话交接](../tasks/HANDOFF.md) · [总任务](../tasks/ROADMAP.md)。

2026-10-19：[QQ风格消息侧栏](web-conversations.md)已接入：消息/联系人分离，圆头像、最近内容、时间、未读、搜索与历史预览联动；已增加按账号缓存和刷新后的好友历史恢复（每人最新1条，最多3路并发）。类型/打包、12项Node模拟测试及此前隔离静态组件截图检查通过，真实账号恢复待用户验证。

2026-10-14新增：[WS分阶段学习路线](临时/WS-00-学习路线与阅读方法.md)。按HTTP入口、握手、升级、心跳、Manager、Client、消息协议、权限转发、Mongo保存、前端历史联动十个阶段讲解实际代码；教学版本与当前实现明确区分，完整分页/离线验证仍待确认。

Dockerfile 的构建原理、参考差异及运行验证见 [用户服务 Docker 部署](../deploy/user-docker.md)。文件已准备，镜像和服务器部署待验证。

- [好友申请](social-friend.md)：Model 和 RPC 骨架已存在，配置接入待修正，业务待实现与验证。




2026-10-13：[WS 在线转发](im-websocket.md)已静态核对，双账号运行验证及前端聊天接入待完成。

- [基础群聊资料与成员](social-groups.md)：基础群管理、群消息/历史和前端已接入，类型/模拟测试/构建通过；服务器建表与真实联调待验收。[六阶段学习文档](groups/README.md)。

- [多账号模拟聊天脚本](simulate-chat.md)：顶部环境变量配置，自动准备账号好友并聊天；Shell服务器运行待验证。
