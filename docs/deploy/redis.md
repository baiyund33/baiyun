# Redis缓存接入与部署

## 2026-10-22：新增独立好友权限缓存

[好友权限缓存部署与对照](../development/friend-permission-cache.md)已实现并本地验证，默认关闭，与列表ReadCache开关独立；只使用social-rpc现有共享网络及Redis地址/认证，不新增组件或端口。需要Redis为noeviction，首次使用需CONFIG GET策略权限，关系版本与dirty写围栏不能被淘汰/清空/回滚；本轮未修改服务器Redis配置或持久化。持久化/恢复丢失围栏不在跨库原子保证范围，恢复时先关闭权限缓存并确认数据库未决写入结束后更换Prefix。

读故障回MySQL；若变更前围栏失败，关系写入返回可重试Unavailable；已提交后解除失败或提交未知则保留围栏、该好友对持续查库。不能照搬列表缓存尽力失效。所有关系写入者必须一致接入，不能混用旧实例/禁用写入实例；当前单social-rpc按文档七文件上传，服务器根层PermissionCache.Enabled=true，仅重建social-rpc，保持池128/既有压测配置。完整诊断需额外导出chat_permission_cache_stats，真实Redis策略/ACL及性能验收待用户。

2026-10-21后续实测：用户已确认服务器开启缓存，修复RPC地址后提供公网120秒约789～860QPS及服务器wrk直连API最高3120.59QPS。详见[完整性能复盘](../development/http-performance-100-to-3000.md)。下文初始“待启用”保留为实施时状态；本次真实性能证据来自用户，非代理远程执行，精确命中率、完整失效/故障验收及资源明细仍待验证，不能把高吞吐等同全部缓存场景已验收。

## 作用、版本与状态

新增好友列表整页缓存：social-rpc读取/填充，user-rpc在改昵称/删用户后写共享失效版本，社交接受/删除好友也已接入失效。代码与隔离测试已实现，默认关闭，服务器启用和真实验收待用户。旧“仅初始化无缓存”状态已更新。

用户此前/data/by Compose声明redis:6.2.12，3333:6379，/data/redis/conf→/redis/config只读，/data/redis/data→/redis/data，读取/redis/config/redis.conf。本轮未访问服务器核实实际镜像/RDB/AOF，沿用组件，不升级版本。应用go-zero1.10.3、已有go-redis/v9 9.21.0。

## 网络、配置与认证

user-rpc/social-rpc已接baiyun_shared，Redis也必须加入。/data/by/docker-compose.yml原redis服务内增加：

```yaml
    networks:
      - default
      - db-shared
```

顶层复用已有db-shared/external:true/name:baiyun_shared，不重复定义；保留原版本、命令、挂载、认证和端口。Redis共网结果仍待用户确认。容器内地址redis:6379；Windows直接运行RPC需填实际可达映射地址，不能用容器DNS。

服务器/data/baiyun/.env合并以下项，不覆盖既有内容：

```dotenv
BAIYUN_READ_CACHE_ENABLED=true
BAIYUN_READ_CACHE_HOST=redis:6379
BAIYUN_REDIS_PASSWORD=实际Redis密码
```

无认证可留空；有认证必须匹配redis.conf。密码含美元符号等dotenv特殊字符时使用单引号包裹字面值，避免插值。真实.env已Git忽略，不能提交/粘贴。两个RPC必须一起升级启用、使用同一Redis及Prefix。旧Redisx保留解析兼容，不再初始化闲置客户端，新层仅ReadCache/BAIYUN_*控制。Compose默认false，即使YAML开启，仍以环境开关为准。

## 部署步骤（Linux）

先备份实际配置及数据，确认共享网络存在，核对Redis实际挂载：

```bash
docker inspect redis --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
cd /data/by
docker compose config --quiet
docker compose up -d --no-deps --no-build --pull never redis
docker inspect --format '{{.Name}}: {{range $name, $net := .NetworkSettings.Networks}}{{$name}} {{end}}' redis user-rpc social-rpc
```

Redis网络修改需up而非restart；重建短暂不可用，安排无压测窗口，原卷不变。三者应共有baiyun_shared。不得使用down -v。网络背景见[MySQL共享网络](mysql-network.md)。

上传源码/pkg/readcache/go.mod/go.sum/根Compose及示例，**保留服务器正式YAML和.env，不覆盖已改好的mysql:3306配置**。编辑.env后：

```bash
cd /data/baiyun
docker compose config --quiet
docker compose build user-rpc social-rpc
docker compose up -d --no-deps --no-build --pull never user-rpc social-rpc
docker compose logs --since 2m --tail 30 user-rpc social-rpc
```

源码变化必须构建；环境变更需up重建，不能仅restart。其余未改业务服务无需重启。使用config --quiet，不输出含凭据的完整config或容器环境。

## 验证

可在已有管理客户端认证后PING，预期PONG；或交互输入密码，不在命令参数放凭据：

```bash
docker exec -it redis redis-cli --askpass
```

无认证时直接redis-cli。进入后：

```text
PING
INFO server
SCAN 0 MATCH baiyun:read:v1:data:friends:* COUNT 50
```

SCAN非0游标需继续才是完整遍历。先请求好友列表再查data键，只有版本键不证明已缓存；不要公开包含好友资料的缓存值。全局keyspace_hits不等于本接口精确命中率。前端验证接受、单向删除、改昵称、Redis故障降级；再按原参数冷/热压测，模拟不能代替容量实测。

## 运维、故障与回退

好友权限缓存是独立客户端，不能套用下方好友分页 ReadCache 的100ms/2秒策略。2026-10-23新增权限缓存有界池、连续失败短路和单请求恢复探测；上传文件、默认参数及验证命令见[权限缓存恢复验收](../development/friend-permission-cache-recovery.md)。仅重建social-rpc，保留Redis noeviction、网络、认证和持久化。新增故障验证使用Redis6.2起支持的CLIENT PAUSE 2000 ALL，需要对应ACL权限且会暂停共享实例所有业务命令2秒；只在专用测试时段带显式开关执行，不改Redis配置/重启/清数据。真实持续运行和故障恢复尚待服务器执行。

在/data/by查看`docker compose logs --since 2m --tail 30 redis`，重启使用同目录redis服务。无法解析名称查共同网络与up是否应用；拒绝连接查Redis就绪/内部6379监听；NOAUTH/WRONGPASS核对认证。.env或YAML错误不通过清空数据解决。

单Redis操作默认100ms、不自动重试；失败读回源，冷却2秒，再自动尝试。失效写仍有界执行；失败不把已提交业务改成失败，旧页可能在剩余TTL内可见，不是强一致性。数据库回源仍可能承压。

默认数据TTL60～74秒，版本键不设TTL，需关注长期数量；不使用KEYS/FLUSHDB/FLUSHALL作为默认排错，不删同实例其他项目键。RDB/AOF及/data/redis/data沿用现有配置，实际持久化状态待核对；缓存不代替MySQL备份。

回退：.env的BAIYUN_READ_CACHE_ENABLED=false，up两个RPC即可，无业务数据迁移，不删除Redis/数据卷。限制包括全局昵称失效范围较广、回源合并仅单进程、无可靠失效队列/监控接口；详见[缓存开发说明](../development/redis-friend-cache.md)。

当前为miniredis Lua/认证/故障/并发验证及Go检查，没有在用户服务器启用、重建Redis或实际带缓存压测，不预先承诺1000QPS。
