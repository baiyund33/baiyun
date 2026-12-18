# 部署文档

- [HY-13 全屏首页、独立市场与流光发布](heiyao-hy13.md) 已部署。

- [HY-10 黑曜前端发布与回退](heiyao-hy10.md) 已上线，包含原商城界面和原白云登录页。

- [HY-09 黑曜生产部署与回退](heiyao-hy09.md) 已上线。重建站内消息服务时必须使用组合配置。

- [黑曜市场本地启动](market.md) 使用隔离 PostgreSQL 17.12、MongoDB 8.0.12、黑曜站内消息和模拟交易。393 次接口检查及营销、交易和咨询 Chrome 流程通过。

- [PostgreSQL迁移与发布](postgresql.md)：新版用户/社交RPC连接43.136.35.79:17890，5表DDL、停写复制工具、序列/缓存切换和回退；本地PG验证完成，服务器待迁移。旧MySQL文档保留供历史与回退。

- [当前工作区后端发布与资料事件启用](backend-compose.md#2026-11-28-后端发布与资料事件启用)（2026-11-28）。部署两个 RPC 的增量发布、已有前端连通验证，以及可选的 MySQL 索引、Kafka 资料主题和回退步骤已核对。服务器发布待执行。

- [权限缓存恢复版上传与验收](../development/friend-permission-cache-recovery.md)：仅重建social-rpc，旧YAML使用新默认值；自动保存诊断与三报告，真实持续/故障测试待执行。

- [好友权限缓存部署](../development/friend-permission-cache.md)：social-rpc独立开关，要求Redis noeviction及写围栏；默认关闭，本地验证通过，服务器策略/ACL/性能待验收。

- [Social RPC连接池参数部署](../development/social-mysql-pool.md)：默认64，可在现有Mysql段设128做单项对照；只重建social-rpc，保留MySQL全局上限，真实验证待执行。

- [Kafka同分区Mongo批量保存](../development/kafka-mongo-batch.md)：同步七个生产Go文件，仅重建im-ws；默认100条/10ms，可通过Kafka配置段调整。保留服务器Enabled/凭据与持久化，服务器性能与故障验证待执行。

- [Mongo业务连接池/命令诊断部署](../development/mongo-driver-diagnostics.md)：适配已测试，WS首次初始化接入已写入；本地新接入验证后同步并仅重建im-ws，真实采样待完成。

- [Kafka同进程分区并行部署](../development/kafka-partition-consumer.md)：上传入口/消费者/新分区处理文件，保持主题配置与压测参数，仅重建im-ws，采集新增队列等待指标。

- [Kafka批量提交部署与复测](../development/kafka-batch-commit.md)：上传三个消费者源码后仅重建im-ws，不改YAML或Broker；保持原参数比较，真实收益待验证。

- [Kafka消费者诊断部署与复测](../development/kafka-consumer-diagnostics.md)：更新im-ws源码并重建，沿用BAIYUN_CHAT_DIAGNOSTICS开关，每5秒输出四段耗时；服务器新版本待部署。

- [Kafka Web管理界面](kafka-ui.md)：独立Kafbat UI v1.5.0，共享网络连接、回环8088和SSH隧道登录；方案已核对，镜像/启动/页面待用户验证。

- [Kafka单节点学习部署](kafka.md)：审阅用户3.6.1片段，建议共享网络广播kafka:9092、持久化与单节点内部主题配置；用户验证Broker、共享网络访问及3分区主题正常；业务接入待实施，代理未远程执行。

- [聊天链路诊断开关与复测](../development/chat-path-diagnostics.md)：social-rpc/im-ws可选5秒汇总；更新.env与Compose、构建并up后启用，默认关闭，服务器待验证。

- [消息突发压测运行](../../tools/ws-loadtest/BURST.md)：本地`/loadtest/messages`控制已有Go引擎，服务器Python入口可指定预编译Go文件；可选容器资源与Mongo只读采样、发压进程generator.jsonl；V2运行轻量计数、结束精确排序。不改业务Compose或部署Kafka，真实容量待用户执行。

- [服务器多账号HTTP压测运行](../../tools/http-loadtest/README.md)：Python标准库+wrk，上传工具目录即可本机直连API；不部署控制端口或修改Compose，真实多账号本机运行待用户。

- [MySQL共享网络持久化](mysql-network.md)：跨Compose使用baiyun_shared外部网络；为当前手动接网提供可重建配置，待用户实施验证。

- [本机HTTP/WS压测控制服务](ws-loadtest-control.md)：127.0.0.1:19090、本地HTTP/loadtest、WS/loadtest/ws；不加入生产Compose或公网Nginx，启动后空闲等待用户发起任务。

## 最新状态：第一版已部署验收（用户确认，2026-10-20）

用户明确确认服务器部署和完整验收已经结束。本项目学习版IM第一版交付完成；下方历史“服务器待验证/待发布”不再代表当前交付状态。代理本轮未独立远程复测，未获取逐项报告或最终运行配置。域名为im.heiyao.icu，用户选择直接向原nginx.conf增加站点，本文档中的include片段方案仍仅作参考。多实例、幂等可靠投递及群逐成员已读不在当前实现范围。

- [im.heiyao.icu / html3站点](nginx.md)：新增站点片段与现有Nginx挂载/include步骤，三组API和WS转发已生成；DNS/证书/frpc端口冲突处理及服务器nginx -t/真实验收待执行。
## 2026-10-20七后端部署文件已补齐

群聊已于本日按用户新授权完成基础代码；用户反馈两张群表创建完成，真实群业务/服务器验收待执行，见[群聊运行步骤](../development/groups/05-web-and-verification.md)。已有7个Go服务和前端已本机构建/启动并完成基础HTTP检查，真实业务/服务器联调待验收。

根docker-compose.yml现含user RPC/API、social RPC/API、IM RPC/API/WS共7个服务，5个新Dockerfile沿用user单阶段构建，user缓存参数已全部修正为type=cache；Go构建排除web/node_modules和web/dist。新增IM API安全示例，正式YAML未修改。用户已反馈群表创建完成，未代执行/查验DDL。

部署入口：[七后端Compose部署](backend-compose.md)。服务配置需按容器网络填写Endpoints或可达Etcd地址，JWT/Origin需与站点一致；前端dist/Nginx生产发布、Docker实测及服务器验收仍待办。本机没有docker命令，未执行镜像构建、Compose运行或服务器发布。下方旧状态按各自日期阅读，最新结果见[当日任务](../tasks/2026-10-20.md)。

2026-10-12仓库配置整理：服务真实YAML保留本机且被Git忽略，仓库仅提供同目录`.example.yaml`。首次部署需先复制示例、填写实际配置，再执行已有Compose命令；挂载路径不变。示例不能直接运行。历史提交曾包含凭据，需更换已暴露的数据库/Redis密码及JWT密钥。详见 [项目准备](../../README.md)。

更新：2026-10-02。实际核对 API/RPC 均为 golang:1.26.8 单阶段编译和运行。根 docker-compose.yml 已创建，统一构建和启动两个应用、只读挂载配置、发布 API 8888；镜像和服务器运行待验证。

Compose 已参照用户提供的服务器文件改为固定容器名、restart: always、列表时区配置及短格式只读挂载；运行前确认两个 YAML 文件存在。

| 组件 | 使用方和作用 | 状态 | 文档 |
| --- | --- | --- | --- |
| user RPC | 用户业务、MySQL 访问，8080 | 用户确认部署和 Ping 成功；CRUD 待验证 | [用户服务 Docker](user-docker.md) |
| user API | HTTP 接口、调用 RPC，8888 | 用户确认部署和 Postman Ping 成功 | [用户服务 Docker](user-docker.md) |
| MySQL | RPC 用户表持久化 | 已有连接代码，服务器部署信息待核实 | [MySQL](mysql.md) |
| Redis | 社交RPC好友列表缓存；用户RPC昵称失效 | 代码/模拟测试已实现，默认关闭；Redis共网、启用与真实验收待用户 | [Redis](redis.md) |
| etcd | RPC 注册、API 发现 | 已提供服务器单节点 Compose 补充片段，部署和可达性待验证 | [etcd](etcd.md) |
| IM WS | JWT握手与消息回显，8890 | 代码/配置已存在；本地启动与连接待验证，服务器部署未配置 | [WebSocket运行](im-websocket.md) |

启动顺序：已有 MySQL、Redis、etcd 可用 → user RPC → user API → HTTP 验证。Ubuntu 服务器上的两个应用使用同一个 Compose 网络，确保从 etcd 发现的 RPC 地址可达。

2026-10-14：前端历史查询新增/api/im开发代理及生产转发说明。依赖Mongo/etcd→IM RPC8082→IM API8891，类型/打包通过，真实历史查询和服务器部署待验证。

- [IM历史查询API](im-api.md)：骨架及8891已存在，JWT配置/RPC客户端/logic待接入，前端代理及服务器部署待完成。

- [IM历史查询RPC](im-rpc.md)：骨架已生成，8082/云etcd/Mongo配置与查询逻辑待实现，未启动或部署。

- [MongoDB](mongodb.md)：P7消息存储依赖，部署指导已提供，待部署与Go接入；不计离线消息已完成。

2026-10-13：Web新增/ws开发代理与生产升级转发说明，WS在线转发及聊天界面已实现；类型/打包通过，生产WS部署及真实双账号验证待完成，见[Web部署](web.md)。

- [Web 前端与双 API 转发](web.md)：生产构建和模拟浏览器检查通过；服务器发布与真实联调待验证。
