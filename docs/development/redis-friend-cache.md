# 好友列表Redis读缓存

初次学习建议先读 [六阶段老师讲解资料](redis-cache/README.md)，本篇作为实现与运维概览。

2026-10-21后续状态：用户确认服务器已开启并提供真实查询压测，公网约850QPS、本机wrk最高3120.59QPS；完整过程及不同测试边界见[性能复盘](http-performance-100-to-3000.md)。下方“待启用”描述是初次实现时状态；精确命中率、写后失效与故障验收仍未完整提供，不能据性能数据宣布全部缓存验收通过。

## 目标、范围和状态

本次只缓存社交RPC ListFriends完整分页响应：好友关系ID、好友用户ID、昵称、创建时间、total；不缓存密码、手机号、JWT或聊天内容，不改变HTTP/proto协议。命中直接返回整页，不查MySQL或用户RPC；未命中继续原CountByUserID→FindByUserID→UserRpc.GetUsers链路。

代码及隔离测试已实现，默认关闭；服务器Redis共网、认证、开启及真实缓存性能待用户操作。不能宣称已达到1000QPS。此前无缓存50并发约464QPS为用户截图基线，不是所有场景容量。

## 参考与差异

已读参考项目`easy-im-master/go-im/apps/social/rpc/internal/logic/friendlistlogic.go`、`internal/svc/servicecontext.go`、`internal/svc/cacheservice.go`及`apps/user/rpc/internal/svc/servicecontext.go`。参考把DB/Redis放在依赖层，但好友列表仍直接查GORM，简单Get/Set没有分页、昵称失效和并发回填保护。

本项目沿用go-zero logic/svc/sqlx；pkg/readcache供两个服务共同使用。已有go-redis/v9 9.21.0改为直接依赖，miniredis2.38.0及其Lua解释器仅用于测试；未复制参考地址/凭据、GORM或后台令牌逻辑，不重新生成已有协议。

## 学习要点

- 旁路缓存：先读Redis，未命中才读数据库，成功结果短时写入；MySQL仍是事实来源。
- 提交后失效：数据库写成功之后让旧版本不可再命中，回滚不更新缓存版本。
- singleflight：同进程相同键的并发未命中共用一次回源，不是跨实例分布式锁。
- Lua：一次脚本内读取版本/缓存，或比较版本再写，避免命令间被其他请求插入；原子范围仅Redis，不包括MySQL。

## 文件与调用链

| 文件 | 职责 |
| --- | --- |
| pkg/readcache/cache.go | 配置、客户端、版本脚本、JSON页缓存、回源合并、超时与降级 |
| pkg/readcache/cache_test.go | miniredis实际Lua、TTL、并发、认证、故障及旧回填验证 |
| apps/social/rpc/internal/config/config.go、internal/svc/servicecontext.go | 可选ReadCache及依赖初始化 |
| apps/social/rpc/internal/logic/listfriendslogic.go | 参数校验→Load→缓存命中/回源loadFriends |
| deletefriendlogic.go、handlefriendapplicationlogic.go | 删除成功或接受事务提交后失效列表版本 |
| apps/user/rpc/internal/config/config.go、internal/svc/servicecontext.go | 同一Redis上的昵称失效写入方，兼容旧Redisx字段 |
| apps/user/rpc/internal/logic/updateuserlogic.go、deleteuserlogic.go | 改昵称/删用户成功后更新profiles版本 |
| 两个RPC入口 | 退出时关闭缓存客户端 |
| 根Compose、.env.example、两个RPC示例YAML | 安全开关/部署参数，默认关闭 |

调用顺序：API取JWT身份→ListFriends校验ID、页码、pageSize→Load用一个Lua读取好友/昵称版本及对应页→命中解码返回。未命中由singleflight合并，回源前再检查是否已有其他请求填好；loadFriends读SQL及用户RPC；编码后Lua再次比较版本，相同才带TTL写入。响应逐请求解码，避免共享指针被调用者修改。

CheckChatPermission等权限逻辑不使用这个显示缓存；好友删除后的聊天权限仍按原数据库链判断。

## 键和失效

默认前缀baiyun:read:v1，两个RPC必须使用相同Redis、前缀和启用状态：

```text
baiyun:read:v1:version:friends:17
baiyun:read:v1:version:profiles
baiyun:read:v1:data:friends:17:page:1:size:20:<好友版本>:<昵称版本>
```

版本是随机标记，不是登录令牌。用户/页码/pageSize隔离；默认数据TTL60～74秒（随机抖动），空页也缓存，SQL/RPC错误不缓存。

| 成功写操作 | 失效范围 |
| --- | --- |
| 单向删除 | 仅操作者friends版本，对方保留关系 |
| 接受好友申请 | 事务提交后一起更新双方friends版本 |
| 拒绝或仅申请状态变化 | 不失效好友页 |
| 改昵称且实际值改变 | profiles全局版本；仅改手机号不失效 |
| 删除用户 | profiles全局版本 |
| 写失败/回滚 | 不更新版本 |

直接DEL会有“旧查询晚返回→重新SET旧值”的竞态。当前回源拿到旧版本后，填充脚本再次检查；版本不同则不写当前缓存。版本键被淘汰后也会随机生成新版本，不回到同一旧代号。版本键不设TTL，数据键过期释放，因此长期需关注每个读过用户的版本标记数量。

profiles全局失效范围较粗，是首版用简单一致性换取较广失效范围，昵称高频变更会降低命中率。没有跨MySQL/Redis事务：提交到失效存在短窗口；Redis失效失败不把已提交业务改成失败，恢复后旧缓存可能在剩余TTL内可见，依靠TTL兜底，不是强一致性/可靠失效队列。多实例共享版本，但回源合并仅本进程。

## 配置与故障

2026-10-21后续：按用户授权，两份本地正式RPC YAML现已补齐ReadCache默认关闭字段，并恢复MySQL容器地址mysql:3306；凭据和其他字段保留。正式YAML继续Git忽略，上传部署待用户；服务器Redis网络/认证未知，未启用缓存。部署见[七服务配置恢复说明](../deploy/backend-compose.md)。

ReadCache默认：Enabled=false、Host=redis:6379、Prefix=baiyun:read:v1、TTLSeconds=60、TimeoutMs=100、FillTimeoutMs=2000。Compose注入相同的：

```dotenv
BAIYUN_READ_CACHE_ENABLED=true
BAIYUN_READ_CACHE_HOST=redis:6379
BAIYUN_REDIS_PASSWORD=实际密码
```

真实值放服务器.env，不能提交/粘贴。环境覆盖ReadCache字段；Compose默认传false，使用Compose时以.env开关为准。直接运行Go也可用YAML。旧Redisx保留解析兼容但不再单独初始化闲置客户端，新层不读取Redisx，避免沿用旧公网地址。

仅单节点Redis/DB0，正常认证；不支持Cluster跨键Lua。单命令默认100ms、无自动重试，实际超时受系统调度影响。失败后本进程冷却2秒并回源，失效写仍尝试，不因冷却跳过。恢复后自动重试；降级仍可能使数据库承压。

某等待者取消只让自己退出；共享回源保留上下文值、脱离单个请求取消但受独立2秒超时限制，SQL/RPC均用新context。独立goroutine内panic变成脱敏错误，不让它绕过RPC恢复机制使进程退出。日志不输出地址/密码/原始响应，冷却限制重复警告；Cache.Stats可供进程内查看命中/回源/降级计数，没有新增公开监控接口。

## 验证与运行

Windows PowerShell，仓库根：

```powershell
go test -mod=readonly ./pkg/... ./apps/... ./tools/... -count=1 -timeout=120s
go vet ./pkg/readcache ./apps/social/rpc/... ./apps/user/rpc/...
go build -mod=readonly ./apps/social/rpc ./apps/user/rpc
```

miniredis实际执行Lua及认证，不访问服务器；覆盖命中不查SQL/RPC、分页/用户隔离、TTL、并发回源、取消等待者、错误不缓存、panic、Redis断开/不响应、坏JSON、删除方向、接受提交/回滚、改昵称/删用户与跨客户端失效。全仓go test ./...被已有docs/development/createuserlogic.go教学文件越界导入internal阻塞，本轮不改该文件掩盖结果；正式应用/公共包/工具单独验证。

服务器步骤见[Redis部署](../deploy/redis.md)。真实验收：冷/热查询；接受后双方刷新；单向删除只改变自己；改昵称后好友页更新；Redis不可达时业务仍可回源；失败写不失效。不清空共享Redis做测试。

先热身一次，再用同一账号、数据和原1/5/10/20/50档位复测；注明高命中单账号场景，再补多账号/冷缓存。同步记录资源、错误和延迟，不只报最高QPS。实测结果见当日任务，未运行真实服务器或race不能写成通过。

阅读顺序：ListFriends→loadFriends→Load→lookup/put脚本→写入失效。之后再学习singleflight/context/原子统计。每用户昵称版本、跨实例回源锁、可靠失效及监控留待实际需求，不引入Kafka或提前建设复杂架构。
