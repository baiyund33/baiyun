# Kafka Web管理界面

状态：2026-10-22方案核对和文档完成，服务器待用户部署；当前业务仍未接入Kafka生产消费。

## 用途与环境

Kafka Broker不自带本次所需的Web管理界面。使用独立Kafbat UI查看主题、分区、消息和消费者组积压；没有业务消费者时组列表为空正常。它不增加Broker、副本或高可用。官方v1.5.0发布和配置文档已核对，镜像拉取及与Kafka3.6.1的实际连接待验证。

## 文件与配置

将以下服务合并进服务器`/data/by/docker-compose.yml`已有services下，沿用顶层db-shared外部网络baiyun_shared，不修改Kafka或数据库服务：

```yaml
  kafka-ui:
    image: ghcr.io/kafbat/kafka-ui:v1.5.0
    container_name: kafka-ui
    restart: unless-stopped
    ports:
      - "127.0.0.1:8088:8080"
    environment:
      TZ: Asia/Shanghai
      KAFKA_CLUSTERS_0_NAME: baiyun
      KAFKA_CLUSTERS_0_BOOTSTRAPSERVERS: kafka:9092
      DYNAMIC_CONFIG_ENABLED: "false"
      AUTH_TYPE: LOGIN_FORM
      SPRING_SECURITY_USER_NAME: admin
      SPRING_SECURITY_USER_PASSWORD: ${KAFKA_UI_PASSWORD:?请设置Kafka界面登录密码}
      JAVA_TOOL_OPTIONS: "-Xms128m -Xmx384m"
    networks:
      - db-shared
    depends_on:
      - kafka
```

在`/data/by/.env`中增加KAFKA_UI_PASSWORD，用户自行设置密码并保留原clusterID及其他变量，不提交真实凭据。384MiB只是UI堆上限，不是总进程内存上限；4G服务器实际启动/内存仍待观察。没有RBAC只读限制，登录者可进行管理操作。

## 部署与访问

Linux服务器：

```bash
cd /data/by
docker compose --env-file /data/by/.env config --quiet
docker compose --env-file /data/by/.env up -d --no-deps kafka-ui
docker compose --env-file /data/by/.env logs --tail 80 kafka-ui
```

仅更新UI，不重建Kafka；depends_on不代表Broker已就绪。镜像失败时检查仓库连通性，不假定代理镜像可用。

Windows本机PowerShell打开隧道并保持运行：

```powershell
ssh -N -L 8088:127.0.0.1:8088 root@43.136.35.79
```

浏览器访问http://127.0.0.1:8088，用户名admin，密码为.env中的值。SSH端口非22时按实际补-p；本机端口占用可将-L左侧改18088，浏览器也改18088。此配置只监听服务器回环，不需要开放公网8088。域名访问需另行配置现有Nginx HTTPS反代与访问控制。

## 验证与排错

预期可登录、集群baiyun在线、主题baiyun.im.messages.v1为3分区；页面与跨容器连接尚未实际验证。JMX没有配置，不把界面当完整CPU/JVM监控。页面不通先看UI状态、日志、SSH隧道；集群离线查共享网络与Broker广播地址kafka:9092。

日常命令在/data/by运行：

```bash
docker compose --env-file /data/by/.env ps kafka-ui
docker compose --env-file /data/by/.env stop kafka-ui
docker compose --env-file /data/by/.env start kafka-ui
```

基准压测时关闭消息实时查看，必要时停止UI减少同机资源干扰，Kafka保持运行。环境变量改变后需要up重建UI，restart不会加载新环境。

## 数据与变更影响

配置由环境提供，无动态配置文件和新数据卷；消息仍在Kafka原by_kafka-data卷。停止或移除UI不会删除Kafka数据，不使用down -v排错。升级前保留UI镜像标签与配置，回退只修改UI并up，不清空Broker数据。

## 官方来源

- https://github.com/kafbat/kafka-ui/releases/tag/v1.5.0
- https://ui.docs.kafbat.io/configuration/misc-configuration-properties
- https://ui.docs.kafbat.io/configuration/authentication/for-the-ui/basic-authentication
