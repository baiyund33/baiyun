# MySQL与业务容器共享网络

## 当前状态与目的

2026-10-21用户服务器输出证实：user-rpc在baiyun_default，mysql手动连接后同时属于baiyun_default/by_default。用户将用户RPC数据库地址改为mysql:3306并提供重启日志；后续好友列表截图50并发约463.94QPS、P95 308.49ms、2次请求超时，是用户截图证据，不是代理远程复测或容量保证。

手动network connect仅修改当前容器，重建可能丢失。方案是创建外部网络baiyun_shared，两个Compose共同引用，不将另一个项目自动管理的默认网络作为长期依赖。按用户授权，仓库根docker-compose.yml已给user-rpc/social-rpc增加default/db-shared网络并声明外部baiyun_shared。用户后续输出已确认user-rpc、social-rpc、mysql均有baiyun_shared并保留原默认网络；代理未远程复测。服务器/data/by/docker-compose.yml不在本仓库，版本、认证、端口、卷保持原样；新增Redis接网另见[Redis部署](redis.md)。

## 文件、部署和连接

Linux服务器，先分别备份/data/baiyun/docker-compose.yml与/data/by/docker-compose.yml。核对MySQL实际挂载，再创建网络：

```bash
docker inspect mysql --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
docker network create baiyun_shared
```

网络已存在时先inspect确认，不重复创建或删除。保留原/data/mysql/data:/var/lib/mysql及其他实际挂载，不换空卷；按现有备份方案保留数据库备份。

仓库业务Compose已在既有user-rpc/social-rpc服务各添加`networks: [default, db-shared]`并包含下方顶层声明，无需上传后重复编辑。MySQL Compose仍需在既有mysql服务添加同一行并在顶层增加：

```yaml
networks:
  db-shared:
    external: true
    name: baiyun_shared
```

以上仅新增属性，不覆盖整份services；已有networks需合并，不能重复键。必须保留default，否则可能失去原RPC/组件间网络。外部网络由管理员显式创建，不随某个项目默认网络的生命周期变化。

容器内数据库地址仍为mysql:3306，账号、密码、im库和参数不变。宿主机或外部管理工具继续用原50150映射。不硬编码容器IP，不把其他不需要MySQL的容器一并加入。

在两个目录先各执行`docker compose config --quiet`，两份均通过后，先更新业务容器以保持现有路径，再更新MySQL：

```bash
cd /data/baiyun
docker compose up -d --no-deps --no-build --pull never user-rpc social-rpc
cd /data/by
docker compose up -d --no-deps --no-build --pull never mysql
```

依赖本地已有镜像，不构建/拉取。网络变更需要up重建，restart不会应用；MySQL容器重建会短暂不可用，安排在没有压测时操作，确认挂载不变并等待其就绪。不使用down -v，不删除数据卷。

## 验证与排错

```bash
docker inspect --format '{{.Name}}: {{range $name, $net := .NetworkSettings.Networks}}{{$name}} {{end}}' user-rpc social-rpc mysql
cd /data/by
docker compose logs --since 2m --tail 30 mysql
cd /data/baiyun
docker compose logs --since 2m --tail 30 user-rpc social-rpc
```

三者应都有baiyun_shared；MySQL保留by_default，RPC保留baiyun_default。之后真实验证登录和好友列表，再重复HTTP压测。仅端口监听/启动日志不能证明数据库访问成功。

无法解析mysql：检查共同网络、服务名及配置是否已通过up应用。连接被拒绝：检查MySQL就绪和3306内部监听。认证失败：核对原有凭据及授权，不更改数据目录进行排错。若重建 MySQL 后日志提示 `Different lower_case_table_names settings for server ('0') and data dictionary ('1')`，说明数据字典按 1 初始化但容器未带参数启动，需在 `/data/by/docker-compose.yml` 的 mysql 服务下补充 `command: --lower-case-table-names=1` 并重新 up。当前数据库版本与运行方式沿用[MySQL部署](mysql.md)，本方案不升级组件。

## 数据、变更及回退

现有数据绑定目录保持不变；持久化网络不等于数据库备份。回退时恢复备份Compose并up对应服务，同时保证RPC与MySQL仍共网或恢复原DSN。不要默认删除共享网络、卷或所有容器；网络有其他使用方时不能清理。配置文件中的真实凭据不得提交仓库或粘贴到日志。

实际网络重建、登录与重测结果待用户提供，不将本文完成当部署完成。下一步先完成本方案验证，再保存无Redis基线并讨论缓存。相关：[后端Compose](backend-compose.md)、[Go HTTP压测](../development/http-go-loadtest.md)。
