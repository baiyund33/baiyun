# Kafka单节点学习部署

最新应用变更：[同分区批量Mongo保存及部署](../development/kafka-mongo-batch.md)。七个生产Go文件一起同步，服务器Kafka段新增MongoBatchSize/MongoBatchWaitMs（默认100/10），保留Enabled/凭据，仅诊断true build/up im-ws。无需改Broker/主题/组或重建Mongo；批量保存的指标calls改为批数，真实服务器收益待验证。

Mongo业务池/命令诊断接入见[驱动监控部署](../development/mongo-driver-diagnostics.md)：新增监控通过现有业务Client初始化传入，沿用诊断开关，仅重建im-ws，不改Mongo/Kafka/连接池配置；新增接入本地验证及服务器采样待用户执行。

最新应用更新：[同进程分区并行部署](../development/kafka-partition-consumer.md)，在已部署批量版上同步im.go、consumer.go及新增partition_consumer.go，仅build/up im-ws。无需改Broker、分区数、消费组、网络或YAML；队列并行不是多个WS实例，服务器复测待执行。

消费代码更新：[50条/100ms批量同步提交](../development/kafka-batch-commit.md)仅需上传consumer.go、consumer_task.go和新增commit_batch.go并build/up im-ws；保留现有YAML/.env与Kafka主题、组及持久化。无需改Broker配置或重建其他容器，正式收益和故障验证待执行。

2026-10-22更新：用户真实小流量100条与500账号/100条每秒3000条均完成受理/保存/实收且Lag归零；3000条每秒30秒高档只发18665/90000、最终齐但目标未达，不能称吞吐提升。为定位消费瓶颈新增[消费者分段诊断与部署命令](../development/kafka-consumer-diagnostics.md)：仅更新im-ws入口/消费者源码，复用既有诊断环境变量，build/up im-ws后同参数复测。不改Broker网络、主题、持久化、提交策略或应用YAML，旧章节的待接入状态为历史记录；真实新诊断结果待用户提供。

## 状态与作用

2026-10-22用户已提供Compose校验通过、by_kafka-data卷创建、Kafka容器启动日志，并确认后续Broker检查正常；记录为用户基本可用确认，代理未远程实测。共享网络客户端与主题已由用户后续输出验证（见文末）；业务接入仍待实施。此前片段审阅问题和未执行状态为历史。目标是后续消息可靠受理和削峰对照；不据既有压测宣称Mongo唯一瓶颈。根业务Compose的im-ws已在default/db-shared，外部网络名baiyun_shared。参考用户实际Kafka镜像标签3.6.1，未拉取验证华为镜像代理内容或摘要，不将其称作当前推荐版本。

## 已发现的问题

用户片段Kafka使用host网络并advertised.listeners=127.0.0.1:9092：对宿主机可用，但桥接业务容器会把元数据里的127.0.0.1解释为自身。listeners负责绑定，advertised.listeners是客户端后续连接的广播地址，二者必须匹配访问方。host绑定0.0.0.0也会占用宿主9092/9093；本方案使用共享桥接网络，不发布宿主端口。

片段未显式配置持久化卷，不能保证重建后保留消息/offset/KRaft元数据；是否已有镜像匿名卷须实际inspect。单broker应显式设置内部offset/事务主题副本因子为1，minISR为1；这是学习版单点配置，不是高可用或容灾保证。heap512MiB仅Java堆上限，不是总内存上限；4核4G同机部署仍需观察GC、页缓存、磁盘和资源竞争，不能承诺吞吐提升。

## 建议服务片段

只替换/data/by/docker-compose.yml的kafka服务，其他数据库/Nginx/网络保留。不要把聊天中转义符、Markdown链接或真实凭据写入YAML。下方是待用户应用的片段，仓库根业务Compose未添加Kafka服务。

```yaml
  kafka:
    image: swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/bitnami/kafka:3.6.1
    container_name: kafka
    restart: unless-stopped
    environment:
      TZ: Asia/Shanghai
      ALLOW_PLAINTEXT_LISTENER: "yes"
      KAFKA_ENABLE_KRAFT: "yes"
      KAFKA_KRAFT_CLUSTER_ID: ${KAFKA_KRAFT_CLUSTER_ID:?请设置一次生成的集群ID}
      KAFKA_CFG_NODE_ID: "1"
      KAFKA_CFG_PROCESS_ROLES: broker,controller
      KAFKA_CFG_CONTROLLER_LISTENER_NAMES: CONTROLLER
      KAFKA_CFG_LISTENERS: PLAINTEXT://:9092,CONTROLLER://:9093
      KAFKA_CFG_ADVERTISED_LISTENERS: PLAINTEXT://kafka:9092
      KAFKA_CFG_LISTENER_SECURITY_PROTOCOL_MAP: CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT
      KAFKA_CFG_INTER_BROKER_LISTENER_NAME: PLAINTEXT
      KAFKA_CFG_CONTROLLER_QUORUM_VOTERS: 1@kafka:9093
      KAFKA_CFG_DEFAULT_REPLICATION_FACTOR: "1"
      KAFKA_CFG_OFFSETS_TOPIC_REPLICATION_FACTOR: "1"
      KAFKA_CFG_TRANSACTION_STATE_LOG_REPLICATION_FACTOR: "1"
      KAFKA_CFG_TRANSACTION_STATE_LOG_MIN_ISR: "1"
      KAFKA_CFG_MIN_INSYNC_REPLICAS: "1"
      KAFKA_HEAP_OPTS: -Xms256m -Xmx512m
    volumes:
      - kafka-data:/bitnami/kafka
    networks:
      - default
      - db-shared
```

在同一份文件顶层合并（有同名段则合并，不能重复键）：

```yaml
volumes:
  kafka-data:

networks:
  db-shared:
    external: true
    name: baiyun_shared
```

业务应用后续Broker应为kafka:9092；宿主127.0.0.1和公网不直接可达，不增加公网Kafka监听。PLAINTEXT无TLS/身份验证，仅供受信任的共享网络学习；扩展部署需另设计认证与网络隔离。暂不改变应用正式YAML或消息确认协议。

## 部署前检查数据

Linux服务器/data/by。先备份现有Compose及.env。已存在Kafka容器时查看镜像、挂载与元数据，不据片段猜测它是空实例：

```bash
docker inspect --format '{{.Config.Image}} {{json .Mounts}}' kafka
docker exec kafka sh -c 'cat /bitnami/kafka/data/meta.properties'
```

如果已有需要保留的数据，先备份/迁移原Kafka数据到目标卷，保留原cluster.id和node.id；不可直接把新空卷挂上去当作无损恢复。现有元数据路径须以实际log.dirs配置为准。无需用户数据库密码，不将其复制进仓库。

只有全新无须保留数据的Kafka实例才生成一次ID：

```bash
docker run --rm \
  --entrypoint /opt/bitnami/kafka/bin/kafka-storage.sh \
  swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/bitnami/kafka:3.6.1 \
  random-uuid
```

将输出写入/data/by/.env的KAFKA_KRAFT_CLUSTER_ID，后续沿用，不在每次启动时重新生成。已有持久化数据沿用meta.properties中的cluster.id。镜像无法拉取或脚本路径不符时停止，核对镜像实际内容，不能认为3.6.1标签保证镜像来源可信/可用。

## 应用与验证

停止其他压测再执行；仅更新Kafka，不重建数据库：

```bash
cd /data/by
docker network inspect baiyun_shared
docker compose config --quiet
docker compose up -d --no-deps kafka
docker compose logs --since 2m --tail 80 kafka
docker exec kafka /opt/bitnami/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --list
```

同容器list验证broker基本响应，空列表可以正常。再用共享网络临时客户端验证元数据广播地址和跨容器可达性：

```bash
docker run --rm --network baiyun_shared \
  --entrypoint /opt/bitnami/kafka/bin/kafka-topics.sh \
  swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/bitnami/kafka:3.6.1 \
  --bootstrap-server kafka:9092 --list
```

预期无连接错误，命令退出0；尚未执行，不等于业务已接入。后续topic/生产消费/消息幂等和顺序需在正式业务接入任务验证。使用docker compose logs、restart kafka日常排错；更改环境/网络后使用up应用，restart不会读取新环境。

## 数据与回退

命名卷kafka-data由/data/by Compose管理，实际名称通常包含项目名前缀，应以inspect为准。不要执行down -v或删除Kafka数据卷来排错。升级/回退前停止相关生产消费并备份数据、元数据、配置和镜像摘要；新数据格式未验证兼容时，不直接降级启动。备份原Compose只回退配置不能自动恢复被空卷替换的数据。

## 核对来源

- Apache Kafka 3.6 broker配置：https://kafka.apache.org/36/configuration/broker-configs/ （advertised.listeners、内部主题副本、log.dirs）。
- Bitnami Kafka镜像说明：https://github.com/bitnami/containers/blob/main/bitnami/kafka/README.md （卷路径、heap、容器网络及历史变更）。当前main为新版本文档，未当作3.6.1镜像运行验证。

本轮只读代码与官方资料、静态解析建议片段；没有Docker/服务器执行、镜像检查、数据迁移或业务接入。

## 用户基本可用确认后的下一步

先验证与业务同处baiyun_shared网络的临时客户端，验证元数据中的kafka:9092可达；沿用已缓存镜像，JVM128MiB仅用于本次轻量CLI，不改变Broker堆：

```bash
docker run --rm --network baiyun_shared \
  -e KAFKA_HEAP_OPTS="-Xms64m -Xmx128m" \
  --entrypoint /opt/bitnami/kafka/bin/kafka-topics.sh \
  swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/bitnami/kafka:3.6.1 \
  --bootstrap-server kafka:9092 --list
```

无错误后创建并描述未来聊天主题（当前待用户执行）：

```bash
docker exec kafka /opt/bitnami/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --create --if-not-exists \
  --topic baiyun.im.messages.v1 --partitions 3 --replication-factor 1

docker exec kafka /opt/bitnami/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --describe --topic baiyun.im.messages.v1
```

全新主题预期PartitionCount3/ReplicationFactor1，每分区Leader1、Replicas1、Isr1；已有同名主题时if-not-exists不改变原分区/副本，以describe实际输出为准。3分区用于后续多个消费执行单元，未来需以conversationID为key并串行处理同分区、正确提交消费位置；topic本身不自动保障业务幂等或端到端有序。不要往此业务主题写随意测试字符串，以免未来消费者遇到非法协议。无业务代码接入前不宣称消息已异步化或Kafka削峰有效。

## 2026-10-22用户服务器验证结果

用户共享网络临时客户端list无错误；baiyun.im.messages.v1创建成功。describe明确3分区/1副本，min.insync.replicas=1，分区0/1/2均Leader1、Replicas1、Isr1。基本部署、元数据地址的跨容器访问及主题验证通过，证据为用户终端输出，代理未代执行。

创建时提示主题点号/下划线可能导致指标名冲突；当前名称只使用点号，无需因该警告重建，避免再创建仅以点号和下划线互换的同名主题。用户随后误把PartitionCount: 3及ReplicationFactor: 1作为shell命令执行，这只是说明性输出不是命令，不影响主题状态。尚未验证业务生产消费、消息幂等/顺序和故障恢复，不宣称Kafka已接入IM。
