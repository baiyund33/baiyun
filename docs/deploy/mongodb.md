# MongoDB 消息存储部署

2026-12-17 [黑曜双端本地启动](market.md)实测 MongoDB 8.0.12 在 127.0.0.1:27081 的独立 market_im 库保存白云好友和群聊。咨询独立写 PostgreSQL。未修改下方服务器配置，历史记录按日期保留。

后续验证：用户执行mongosh的show dbs成功，输出admin/config/local，认证与数据库查询记录为用户验证；代理未连接服务器。图形客户端显示问题不等于Mongo没有admin库。实际补丁版本、镜像摘要和持久化挂载仍待核实，Go应用接入未完成。

2026-10-13：P7-01部署指导，待用户执行。尚未接入Go代码或验证服务器。用户确认在线双账号互发正常，消息持久化/历史/离线补取仍未实现。

## 用途与环境

计划供IM消息存储及历史查询使用；当前WS仅在线转发。Ubuntu服务器Docker Compose沿用用户已有 `/data/by/docker-compose.yml`，本地不能读取服务器文件，以下是待用户添加到既有services的片段。镜像 `mongo:8.0` 固定主次版本系列，实际补丁版本/镜像摘要部署后记录，不宣称已验证。

参考 [Docker官方mongo镜像](https://hub.docker.com/_/mongo)，持久化目录 `/data/db`，初次初始化管理员位于admin认证库。参考项目 `go-im/apps/im/model/chatlogtypes.go`、`chatlogmodel.go`、`ws/internal/logic/conversation.go`，后续借鉴消息先存储的设计，不复制其凭据或Kafka实现。

## 配置

服务器 `/data/by/.env` 增加 `MONGO_ROOT_USER=admin` 与 `MONGO_ROOT_PASSWORD=自行设置的强密码`，不提交此文件。密码不写进仓库示例或终端命令；实际服务器使用者应替换占位值。

```yaml
  mongodb:
    image: mongo:8.0
    container_name: mongodb
    restart: always
    ports:
      - "27017:27017"
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_ROOT_USER:?请设置MongoDB用户名}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_ROOT_PASSWORD:?请设置MongoDB密码}
      TZ: Asia/Shanghai
    volumes:
      - /data/mongodb/data:/data/db
```

将片段放入既有services，与mysql/redis/etcd同级，不再新增第二个services。云安全组27017只允许当前开发电脑公网IP；不可向所有来源开放。本地Go连接服务器可达地址；未来Compose内使用mongodb:27017，localhost代表自身。业务数据库拟用baiyun_im，管理员认证库admin；接入前再创建仅业务库读写账号。

## 操作（服务器Linux）

```bash
cd /data/by
mkdir -p /data/mongodb/data
docker compose config --quiet
docker compose up -d mongodb
docker compose ps mongodb
docker compose logs --tail=50 mongodb
docker compose exec mongodb mongosh -u admin --authenticationDatabase admin -p
```

用户名若修改，同步替换mongosh的admin。-p交互输入密码，避免密码出现在命令参数。进入mongosh后执行 `db.runCommand({ ping: 1 })`，预期ok为1。当前未执行，结果待用户提供，不需要发送密码。

日志若包含凭据应先脱敏。重启 `docker compose restart mongodb`；停止 `docker compose stop mongodb` 不删除持久化目录。初始化环境变量只在空数据目录首次建用户，后续改.env不会自动修改数据库密码，不能通过删目录重置账号。数据保留在/data/mongodb/data；升级前需要备份与验证恢复，本步骤不升级已有实例或删除数据。

部署成功后才增加WS Mongo配置、Model与ServiceContext；当前不改变离线发送行为。部署与应用接入验证分别记录。


## 2026-10-20群消息结构
chat_log新增可选groupId字段，群conversationId为group_<群ID>、toUserId=0；旧私聊字段不回填，私聊会话聚合已排除正数groupId。应用不自动创建索引；大量历史查询前核对getIndexes，缺少合适索引时安排conversationId升序与_id倒序复合索引。没有执行云Mongo写入、迁移或建索引。退出/解散不删除Mongo消息，回退旧代码须保留群/私聊过滤兼容，见[历史隔离与回退](../development/groups/05-web-and-verification.md)。

## 2026-10-22历史查询索引实测

本节为后续实际状态，前文“尚未接入”是早期部署记录。用户服务器MongoDB实际版本8.0.32，应用库baiyun_im、集合chat_log估计945152条。仅有_id_时，17_18会话历史倒序取20条实际返回13条，executionStats显示扫描945152个索引键和文档、耗时1901ms；与此前约2秒RPC超时相吻合。

用户在mongosh执行以下普通复合索引创建后，相同查询使用新索引，扫描13个键和文档、返回13条、耗时3ms。属于单次相同查询前后对照，不代表压测吞吐或所有查询性能；网页恢复仍待用户验证。代理未连接或修改远程数据库。

```javascript
const im = db.getSiblingDB("baiyun_im");
im.chat_log.createIndex({ conversationId: 1, _id: -1 }, { name: "conversationId_1__id_-1" });
im.chat_log.find({ conversationId: "17_18" }).sort({ _id: -1 }).limit(20).maxTimeMS(5000).explain("executionStats");
```

mongosh中每条命令整行粘贴，不能执行完find后再单独粘贴.sort。已有同名同定义索引无需重复建设；创建时暂停压测，等待完成。索引保留消息数据，增加磁盘与写入维护成本，随数据库持久化保留，不需重启应用/修改YAML/重建镜像；当前应用仍不自动创建索引。会话列表聚合与未读统计需另查执行计划，不能将该历史索引视为全链路修复。不要删除数据或索引作为默认回退。
