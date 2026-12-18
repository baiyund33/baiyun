# 已完成PG数据迁移后的RPC配置更新包

适用：2026-12-05，服务器43.136.35.79:17890/bydatabase已完成五表导入，两个新版RPC已构建。本包不重复迁移，不新建或清空数据，不改PG容器，不包含密码。

只修改 `/data/baiyun/apps/user/rpc/etc/user.yaml` 与 `apps/social/rpc/etc/social.yaml`：删除旧Mysql段；Postgres池各32、DataSource空（由已合并.env提供）；两服务ReadCache.Prefix统一为baiyun:read:pg:v1；社交PermissionCache.Prefix为baiyun:permission:pg:v1。

Etcd、UserRpc、Redis密码/地址、缓存Enabled/TTL/Timeout、ProfileEvents及其他字段保留。`.env`和Compose只读预检、不覆盖。无需修改HTTP API、IM RPC/WS、MongoDB、Kafka或重建镜像。

YAML片段只用于核对，不是完整运行配置，不要拿它们直接覆盖服务器YAML。以服务器原文件合并才能保留线上参数。

## FinalShell操作

将 `baiyun-postgres-config-20261205.zip` 上传到 `/tmp`，执行：

```bash
unzip -o /tmp/baiyun-postgres-config-20261205.zip -d /tmp
cd /data/baiyun
python3 /tmp/baiyun-postgres-config-20261205/apply_config.py --check
```

预检通过后短暂中断两个RPC，等待stop结束（期间相关API和发消息可能失败，应安排短维护窗口并停止压测；不要同时做好友关系变更）：

```bash
docker compose stop user-rpc social-rpc
python3 /tmp/baiyun-postgres-config-20261205/apply_config.py --apply
```

脚本检查两容器已停止后，在 `/data/baiyun-backups/pg-config-<UTC时间>-<随机值>` 备份原YAML，再原子替换单个文件；第二个写入失败时尝试恢复已写文件。备份含原凭据，目录700/文件600。修改成功后：

```bash
docker compose config --quiet
docker compose up -d --no-deps --force-recreate user-rpc social-rpc
docker compose ps user-rpc social-rpc
docker compose logs --since 2m --tail 80 user-rpc social-rpc
```

任何一步出错先保留现场；配置脚本失败后不要直接启动未确认的配置。若需要回退，将脚本打印备份目录内user.yaml/social.yaml复制回对应路径，再重新创建两个RPC。这里的回退仅回退配置，不代表能在PG已有新数据后切回MySQL。

最后刷新网页，旧账号重登、好友列表、两人互发、刷新后历史、群和资料改名刷新验证。只做配置更新，不用上传原代码大包、.env或再次导入数据。

## 预检边界

脚本仅接受本项目现有的普通顶层块映射、两空格字段缩进、keyword形式PG DSN和Compose environment列表形式；重复键、锚点/行内映射等不自动重写，报错时不要贴出含密码原文。预检检查变量存在和地址/库名，不证明数据库认证或容器实际运行变量；服务器启动和业务结果仍需用户验证。它不会获取公网页面、连接数据库或修改其他服务。
