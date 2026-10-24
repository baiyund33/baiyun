# 七个后端服务的 Compose 部署

2026-10-21 P10-37：权限校验改用一次双向关系SQL，诊断指标改为friend_sql_mutual；本轮仅构建并up social-rpc即可，保持上一轮Compose/网络/.env开关/正式YAML，不需数据库迁移。真实性能待同参数复测。[变更与命令](../development/chat-path-diagnostics.md#p10-37双向好友权限合并为一次sql)。

2026-10-21 P10-35：基于用户补齐网络的最新根Compose重新加入两个诊断变量；保留user-rpc/social-rpc/im-rpc/im-ws的default+db-shared，以及顶层external baiyun_shared。静态解析和结构对照通过，仅新增social-rpc/im-ws两条环境变量。上传后仍需服务器config校验和up应用；Mongo/MySQL/Redis所属Compose需自行持久化同一共享网络，不能依靠本业务Compose替它们接网。

2026-10-21聊天诊断：social-rpc/im-ws新增BAIYUN_CHAT_DIAGNOSTICS环境变量，默认false。上传对应源码/pkg/chatdiag/Compose后构建并up两个服务，开启需要更新.env并重建容器，restart不足以更新环境；保留正式YAML与凭据，WS会中断。采集后关闭并up。无新端口/卷或池参数调整。[部署与复测命令](../development/chat-path-diagnostics.md)。本机测试通过，服务器未代部署。

2026-10-21 RPC地址恢复：用户登录截图报Unavailable/dial 172.22.0.2:8080 i/o timeout，证明API无法连接所选RPC地址，未证明密码错误。双网络自动注册选错网卡为候选原因，未远程inspect确认。为单机Compose采用已有文档的服务名直连方案，本地六份正式YAML共七处客户端改为Endpoints：user API/social RPC/IM RPC的UserRpc→user-rpc:8080；social API/IM RPC/WS的SocialRpc→social-rpc:8081；IM API.ImRpc→im-rpc:8082。各RPC服务端Etcd注册保留，其余字段经结构化比较不变，包括此前mysql:3306/ReadCache配置。客户端不再依赖etcd选择地址；容器默认网络仍须正常，RPC进程须监听对应端口。上传六份后在/data/baiyun执行 `docker compose restart social-rpc user-api social-api im-rpc im-api im-ws`，再查看日志并重新登录；仅挂载配置变化不需构建镜像，重启会中断现有WS。静态校验通过，未实际远程恢复或压测；若仍报错，检查user-rpc状态/日志及两容器网络，不能仅凭本次改动认定恢复。

2026-10-21配置恢复：用户误用本地配置覆盖服务器后，已明确授权修改本地正式YAML。当前 apps/user/rpc/etc/user.yaml、apps/social/rpc/etc/social.yaml 的 Mysql.DataSource 已改用 mysql:3306，原凭据/库名/连接参数保留；两份新增 ReadCache（默认关闭、redis:6379、统一前缀及60秒/100ms/2000ms）。其余五份正式YAML、既有etcd/Mongo地址和JWT未改。此前“未修改正式YAML”仅是历史状态。两份文件保持Git忽略，用户需单独上传对应路径；本机不再适合直接用这两份配置启动RPC，mysql服务名要求容器共网。本次静态YAML与非目标字段不变检查通过，未远程应用；缓存开启仍待Redis网络认证确认。仅修改挂载YAML时重启两个RPC；缓存代码镜像若尚未更新，先按Redis部署文档构建/up。

2026-10-21缓存更新：user-rpc/social-rpc共用BAIYUN_READ_CACHE_ENABLED/HOST及BAIYUN_REDIS_PASSWORD，默认禁用。按[Redis部署](redis.md)把redis接入baiyun_shared并配置服务器.env后，需构建两个RPC再up应用；保留服务器正式YAML，勿覆盖内网数据库配置。新增缓存尚未远程启用验收。

2026-10-21网络更新：根Compose的user-rpc/social-rpc已声明default及外部共享网络baiyun_shared。首次启动前创建该网络，并在MySQL所属Compose接入；详见[共享网络持久化](mysql-network.md)。业务文件可直接上传，服务器应用待用户执行。第一版部署已由用户确认完成，下方早期“待验收”为历史记录，本次仅新增网络配置尚待验证。

更新：2026-10-20。部署文件已补齐，尚未在Docker中构建或在服务器启动验证。本机没有docker命令，不把静态检查写成容器部署成功。用户已反馈群表建好，真实群业务仍待验收。

## 作用、版本和参考

根目录 `docker-compose.yml` 管理7个Go进程，继续复用服务器已有MySQL、Redis、etcd、MongoDB，不重新创建这些组件，也不包含前端/Nginx。每个服务一个镜像、一个容器，沿用user模块的单阶段 `golang:1.26.8`：镜像构建时下载依赖并编译，容器启动时直接运行二进制。go.mod要求Go1.26.7。单阶段便于理解，但镜像包含Go工具链与源码，体积较大。

参考 `go-im/docker-compose.yaml`、`go-im/deploy/dockerfile/Dockerfile_social_rpc_dev`、`Dockerfile_im_ws_dev` 的独立服务组织；当前不照搬其预编译bin、旧镜像、凭据和宿主目录，改为本项目Dockerfile构建及只读挂载配置。所有build.context均为仓库根目录，因为七个服务共用根go.mod。

## 服务、端口和配置

| Compose服务/镜像 | Dockerfile | 宿主机端口 | 仓库配置 → 容器路径 |
| --- | --- | --- | --- |
| user-rpc / baiyun-user-rpc:1.0.0 | apps/user/rpc/Dockerfile | 不发布，内部8080 | apps/user/rpc/etc/user.yaml → /app/etc/user.yaml |
| user-api / baiyun-user-api:1.0.0 | apps/user/api/Dockerfile | 8888 | apps/user/api/etc/user.yaml → /app/etc/user.yaml |
| social-rpc / baiyun-social-rpc:1.0.0 | apps/social/rpc/Dockerfile | 不发布，内部8081 | apps/social/rpc/etc/social.yaml → /app/etc/social.yaml |
| social-api / baiyun-social-api:1.0.0 | apps/social/api/Dockerfile | 8889 | apps/social/api/etc/social.yaml → /app/etc/social.yaml |
| im-rpc / baiyun-im-rpc:1.0.0 | apps/im/rpc/Dockerfile | 不发布，内部8082 | apps/im/rpc/etc/im.yaml → /app/etc/im.yaml |
| im-api / baiyun-im-api:1.0.0 | apps/im/api/Dockerfile | 8891 | apps/im/api/etc/im.yaml → /app/etc/im.yaml |
| im-ws / baiyun-im-ws:1.0.0 | apps/im/ws/Dockerfile | 8890 | apps/im/ws/etc/im.yaml → /app/etc/im.yaml |

配置统一只读挂载，镜像构建通过.dockerignore排除etc和.env。真实YAML保持Git忽略。各etc目录的example仅为填写参考，不能将占位值直接用于运行；新增IM API示例默认面向Compose的im-rpc服务名。本次未修改任何正式运行YAML。

七容器均配置TZ=Asia/Shanghai、NO_PROXY=*：服务运行时不经过环境HTTP代理，避免RPC连接转向7897。这不是关闭宿主机代理，也不是构建阶段的代理设置。依赖下载使用Dockerfile中的GOPROXY；BuildKit的/go/pkg/mod和/root/.cache/go-build缓存可复用。不要为了日常发布执行缓存清理或--no-cache。

## 先准备容器地址

配置仍需用户按服务器环境填写；Compose不会把本机YAML地址自动替换成服务名。

容器中的127.0.0.1指该容器自己。例如social-api不能用127.0.0.1:8081访问social-rpc。同一Compose默认网络可按服务名访问：

| 使用方配置块 | 可使用的Endpoints地址 |
| --- | --- |
| user API.UserRpc、social RPC.UserRpc、IM RPC.UserRpc | user-rpc:8080 |
| social API.SocialRpc、IM RPC.SocialRpc、WS.SocialRpc | social-rpc:8081 |
| IM API.ImRpc | im-rpc:8082 |

如果选择Compose服务名直连，以social API为例，将该客户端原Etcd块**替换**为：

```yaml
SocialRpc:
  Endpoints:
    - social-rpc:8081
```

这是单服务器部署的简易选择。若继续使用Etcd发现，则客户端Etcd.Hosts必须能从容器连接，RPC注册的地址也必须能从调用容器连接；不要让本机开发和服务器实例共享同一发现键而互相发现不可达地址。各RPC服务自身Etcd注册配置可以保留，客户端直连不依赖其发现结果。详见[etcd](etcd.md)。

RPC ListenOn保持0.0.0.0及表中内部端口；HTTP Host保持0.0.0.0。MySQL/Redis/Mongo若在另一份Compose中，默认不属于本网络，不能直接用mysql/redis等服务名；填写可达宿主机地址和发布端口，或明确把两份Compose接入同一个外部网络。不要修改或清空已有数据库数据卷。连接详见[MySQL](mysql.md)、[Redis](redis.md)、[MongoDB](mongodb.md)。

所有签发/校验JWT的服务使用相同AccessSecret。WS AllowedOrigins填写用户实际打开的前端站点来源（协议+域名+端口），不是容器名或WS URL；正式站点通过HTTPS/WSS及Nginx转发见[Web部署](web.md)。IM RPC与WS连接同一Mongo业务库和chat_log集合。

## Ubuntu服务器执行

前置：Docker Engine与Compose插件、可用镜像源及网络、七个正式YAML文件存在，依赖中间件可用，用户/社交表已初始化。群表见[群聊运行文档](../development/groups/05-web-and-verification.md)。固定container_name要求服务器没有其他同名容器；已有user容器应通过其原Compose项目更新，不要在不同项目目录重复创建同名容器。

项目按此前目录上传到 `/data/baiyun` 后，在Linux终端执行：

```bash
cd /data/baiyun
docker compose config --quiet
docker compose up -d --build
docker compose ps
docker compose logs --tail=100 social-rpc social-api im-rpc im-api im-ws
```

检查配置时用--quiet，避免将真实展开配置贴入日志。--build保证这次源码变化被编入镜像；仅修改YAML通常只需重启对应进程。depends_on只安排容器启动顺序，不保证RPC或数据库已经就绪；初次启动失败时先检查依赖和日志，确认可达后再重启相应服务。

依赖顺序：MySQL/Redis/etcd/Mongo → user-rpc → social-rpc → im-rpc；user-api依赖user-rpc，social-api依赖social-rpc，im-api依赖im-rpc，WS依赖social-rpc。WS直接访问Mongo，不需要调用im-rpc。

## 验证与排错

1. docker compose ps确认7个容器运行，日志无配置/连接错误；Running不等于业务健康。
2. Linux服务器无JWT请求 `curl -i http://127.0.0.1:8889/api/social/groups`、`curl -i http://127.0.0.1:8891/api/im/groups/1/messages`，应401而非404。
3. 从正式前端站点登录，再验证好友、单聊、群创建/邀请/发送/历史及非成员拒绝；本轮没有代执行这些步骤。
4. 连接拒绝先查容器YAML地址与内部端口；读server preface异常查是否误连HTTP/代理端口；MySQL1146检查实际业务库及表；JWT401查有效期/共享密钥；WS403查AllowedOrigins与Nginx握手转发。

日常操作：`docker compose logs -f im-ws`查看WS日志，`docker compose restart social-api`重启单服务。停止应用可执行 `docker compose stop`；本Compose没有业务数据卷，MySQL/Mongo的数据由已有组件部署管理，不需要通过删除数据恢复应用。

发布前保留上个版本镜像和配置，升级时修改对应image标签并重新构建。回退时恢复旧标签和匹配配置，以 `docker compose up -d --no-build --pull never` 使用本地保留的镜像；先检查 `docker image inspect 镜像名:旧版本` 确认存在。数据库不自动回退；已有群消息回退旧版时必须保留单聊排除群记录的兼容过滤，不能将删除数据作为回退步骤。

## 本次验证边界

本机未安装docker，未执行compose config、镜像构建或服务器发布。只验证YAML解析、服务清单/依赖/路径/端口、Dockerfile入口与缓存语法、正式挂载文件存在性，结果记录于当日任务。服务器仍需执行上述命令并完成真实业务验收。前端生产容器与Nginx不属于本次补齐范围。


## 2026-10-22 Kafka代码与工具发布范围

Kafka相关Go后端修改尚未部署时，上传apps/im/ws、apps/im/models和go.mod/go.sum，保留服务器正式YAML/.env；先维持Kafka.Enabled=false，在/data/baiyun执行docker compose up -d --no-deps --build im-ws并查看该服务日志。Dockerfile按包构建，包含新增主包consumer_runtime.go；仅restart不会编译源码。原基础Kafka/数据库不因本次代码重复创建。tools/ws-loadtest是独立工具，Python默认临时构建，无需为工具重建业务服务；公网前端另行npm build并发布静态文件。代理本轮未上传/部署/重启或开启开关，后续配置与真实小流量验证待用户。详见[Kafka消息压测V3](../development/kafka-message-loadtest.md)。
