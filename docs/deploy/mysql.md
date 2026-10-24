# MySQL 接入与部署记录

2026-10-22后续：social入口关闭逐SQL普通成功日志，保留慢/错及诊断；仅上传apps/social/rpc/social.go并诊断true build/up social-rpc，保持池128/现有MySQL配置做单项对照。见[操作记录](../development/social-mysql-pool.md)，尚未服务器复测，不改数据库容器。

2026-10-22：[social-rpc应用连接池参数及部署](../development/social-mysql-pool.md)已实现，Mysql.MaxOpenConns默认64，服务器单项试验128需核对总上限151与其他服务余量。仅上传两个Go文件、保留DataSource手动加字段并重建social-rpc；不改MySQL全局限制/空闲连接数/持久化，服务器收益待验证。

## 2026-10-21：现有数据目录与启动大小写设置冲突

用户提供 MySQL 8.0.33 日志：`MY-011087` 显示 server=0、data dictionary=1，随后数据字典初始化失败并退出。确认本次启动值与已有数据目录的初始化值不一致；不是根据这段日志判断数据已丢失。`skip-host-cache` 的弃用警告不是此次退出原因。

在服务器 `/data/by/docker-compose.yml` 的 `mysql` 服务中恢复 `--lower-case-table-names=1`。已有 `command` 时保留原参数并追加或修正这一项，不能新增第二个 command 键；或在已挂载并实际读取的配置文件 `[mysqld]` 下恢复 `lower_case_table_names=1`。不要清空数据目录、删除卷或重新初始化。已有端口、持久化挂载与共享网络保持原值。

Linux 服务器执行（修改前先备份配置）：

```bash
cd /data/by
cp docker-compose.yml "docker-compose.yml.bak.$(date +%Y%m%d-%H%M%S)"
# 编辑 mysql 的 command 后：
docker compose config --quiet
docker compose up -d --no-deps --no-build --pull never mysql
docker compose logs --since 2m --tail 60 mysql
docker compose ps mysql
```

Compose 参数变化须 up 重建容器，restart 不会应用新的 command。预期看到 ready for connections，不再重复 MY-011087；再交互登录 `docker exec -it mysql mysql -uroot -p`，执行 `SHOW VARIABLES LIKE 'lower_case_table_names';`，应为 1，并检查原业务库可访问。参数 1 表示表名存为小写、比较不区分大小写，不控制字段内容的大小写。

依据：[MySQL 8.0 标识符大小写规则](https://dev.mysql.com/doc/refman/8.0/en/identifier-case-sensitivity.html)。官方禁止初始化后改用不同设置；这里是恢复现有数据要求的值。实际服务器 Compose 不在本地仓库，本轮仅指导和维护文档，修复结果待用户执行确认。

状态：连接及用户 model 已存在，服务器安装方式、版本和持久化信息待确认；未由代理部署或查询数据库。

1. **作用与使用方**：user RPC 的 UserModel 保存用户。API 经 RPC 访问 MySQL。`apps/user/rpc/models/user.sql` 定义用户表，phone 唯一。
2. **环境与版本**：Go 1.26.7、go-zero 1.10.3；服务器容器实际为 MySQL 8.0.33（CentOS/RHEL 8 基础镜像），Docker Compose 部署。
3. **文件与配置**：RPC etc/user.yaml 的 Mysql.DataSource；账号、密码、数据库和端口由用户提供，本文不复制真实值。容器以只读配置挂载读取凭据。/data/by/docker-compose.yml 维护 MySQL 服务，数据目录初始化时固化了 `lower_case_table_names=1`。
4. **部署步骤**：沿用远程实例；先确认版本、端口和应用账号权限，再用 DataGrip 连接 DataSource 指定数据库。user 表不存在时执行 user.sql；已有同名表先核对结构。
5. **应用接入**：ServiceContext 使用 sqlx.NewMysql，再交给 models.NewUserModel。外部数据库填写可达地址，容器内 localhost 是自身。
6. **验证**：DataGrip 执行 SELECT VERSION() 和 SHOW CREATE TABLE `user`，再用专用测试用户验证 CRUD 和数据库记录。历史截图的 1062 证明当时链路到达 MySQL，不能认定全部 CRUD 成功或当前连接可用。
7. **日常操作与排错**：
   - 数据库日志、停止和重启：`cd /data/by && docker compose logs --tail 30 mysql`。
   - 连接超时查网络；认证失败查权限；1062 为唯一键重复。应用日志命令见 [Docker 部署](user-docker.md)。
   - `Different lower_case_table_names settings for server ('0') and data dictionary ('1')`（错误码 MY-011087 / MY-010020）：MySQL 8.0 数据字典在初次初始化时固化了 `lower_case_table_names=1`，容器重建若未指定该参数会默认使用 0，导致与数据字典冲突而退出。排错方式：在 `/data/by/docker-compose.yml` 的 `mysql` 服务下补齐 `command: --lower-case-table-names=1`（或挂载的 `my.cnf` 中设置 `lower_case_table_names=1`），再重新 `docker compose up -d ... mysql`。
8. **数据与变更影响**：数据目录/卷、备份及恢复待核实。应用部署不删表；改表前先准备备份和迁移方案。

### 2026-10-05 好友 RPC 接入

apps/social/rpc/etc/social.yaml 已配置 social.rpc 注册键、监听8081，UserRpc.Etcd 使用既有用户服务发现键 user.rpc；ServiceContext 已初始化用户 RPC 客户端和 sqlx FriendRequestModel。启动前需 user RPC 可用、friend_request 表已创建，应用数据库必须对应 SQL 实际执行的数据库。未新增中间件容器；social Dockerfile/Compose 部署尚未核对，当前只是本机 RPC 接入。代理未构建、启动或验证连接。

## 2026-10-06 好友关系表规划

接受申请需要同数据库InnoDB friend表（双向两行、唯一用户对）及事务；当前仅指导用户编写apps/social/rpc/models/friend.sql，文件/实际建表尚未确认。使用social现有Mysql.DataSource对应的数据库，保留friend_request，不改用户表，不删除数据。新表与处理功能未验证。

2026-10-06：用户反馈friend表SQL已执行，本机SQL和FriendModel已存在。代理未连接数据库核实实际结构/唯一索引；接受事务及数据库验证待后续完成。


## 群聊表规划（2026-10-20，未执行）
群资料/成员复用社交服务连接的业务库。最新状态：chat_group.sql与group_member.sql及goctl Model、事务逻辑已经实现，尚未在服务器执行DDL。建表前核对当前业务库并备份；执行两个SQL文件，检查SHOW CREATE TABLE。若已有旧chat_group缺status，CREATE IF NOT EXISTS不会补列，须按[群聊建表与验收](../development/groups/05-web-and-verification.md)先检查再迁移。角色、唯一索引、100人容量与事务见[表与事务](../development/groups/01-models-and-transactions.md)。回退不默认删表或现有数据。
