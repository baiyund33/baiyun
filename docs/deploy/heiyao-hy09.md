# HY-09 黑曜单站发布和回退

2026-12-17 已发布到 [黑曜](https://im.heiyao.icu/)。用户要求沿用原 IM 数据、黑曜从空表起步。付款和交付仍为模拟操作。桌面导出没有上传。此文优先于早期单独发布 IM 的说明。

## 实际环境

- Ubuntu x86_64、Docker Compose v5.1.4。原项目 /data/baiyun，沿用原 docker-compose.yml、.env、baiyun_default、baiyun_shared 和原用户、社交、IM RPC/API。新增容器与 im-ws 由[覆盖文件](../../deploy/hy09/compose.yaml)定义。Linux amd64 可执行文件由 Go 1.26.7 交叉编译，挂在当前 baiyun-im-ws:1.0.0 镜像内运行。原容器重启策略保留，新增常驻进程使用 unless-stopped。
- PostgreSQL postgres:17.0 的 bydatabase 保留 IM 五表。沿用 BAIYUN_USER_POSTGRES_DSN 为商品、营销、交易和 WS 通知提供同库连接。交易 RPC 每秒检查超时。im-ws 通过 LISTEN baiyun_trade 推送状态，保留原 Kafka 设置和 mongo:8.0 的 baiyun_im.chat_log。未改消息存储和已有数据库卷。
- 商品、营销、交易分别使用私网 RPC/API 8083/8892、8084/8893、8085/8894。用户 RPC 通过 user-rpc:8080 访问。新业务端口未直接对公网发布。[内层 Nginx](../../deploy/hy09/site.conf) 使用服务器已有 nginx:1.23.4，127.0.0.1:13010 映射容器 8080，按 Docker 服务名转发。现网 nginx-web 使用 host 网络，保留原 TLS、/api/user/、/api/social/、/api/im/ 和 /ws，仅把新增业务路由交给内层代理。统一静态页面位于 /data/nginx/html3，保留原资源供切换前已打开的页面使用。
- 当前发布目录 /data/baiyun-releases/hy09-20261217-085034，备份目录 /data/baiyun-backups/hy09-20261217-085034。私有运行目录 /data/baiyun/.hy09-runtime 权限 0700，内含 im.yaml、release.env、code-key，文件 0600。不要上传、输出或提交这些文件。旧令牌用原密钥，兑换码使用独立稳定密钥。不会自动授予旧账号运营权限。BAIYUN_PROMOTION_ADMIN_IDS 只应配置已核实的正整数 ID，逗号分隔。不要用本地演示管理员。

## Windows 侧准备

PowerShell 在仓库根目录执行 `.\deploy\hy09\build.ps1`。该脚本生成 bin/hy09 下带时间的 Linux 包，包含 8 个二进制文件、4 份建表 SQL、站点、运行模板与校验清单。通过已核对主机指纹的 SSH 连接传输，核对压缩包 SHA-256 后解压。此次包 SHA-256 为 `6A66FC580AE2DB1ABAEC1523423CF279F83B25653B046933D20131FA78A0C640`。[site.py](../../deploy/hy09/site.py) 本次单独上传并校验，后续构建已包含。原项目三个 RPC 协议的 SHA-256 与本地匹配。数据验证见[迁移开发记录](../development/heiyao-migration.md)。

## 服务器操作

以下仅用于本次 Linux Bash 环境。先设置本次发布变量。**不要单独使用原项目的 docker compose up 重建 im-ws**，否则会丢失交易通知与咨询接入。不要把含凭据的 compose config 输出到日志。

```bash
set -euo pipefail
umask 077
cd /data/baiyun
rel=/data/baiyun-releases/hy09-20261217-085034
bk=/data/baiyun-backups/hy09-20261217-085034
export HY09_ORIGIN=https://im.heiyao.icu HY09_NGINX_IMAGE=nginx:1.23.4
export HY09_ROOT="$rel" HY09_RUNTIME="$PWD/.hy09-runtime"
export HY09_RUNTIME_IMAGE=baiyun-im-ws:1.0.0
export HY09_VERIFIED_BACKUP="$bk/im.dump"
dc() {
  docker compose --env-file "$PWD/.env" --env-file "$HY09_RUNTIME/release.env" \
    -f "$PWD/docker-compose.yml" -f "$rel/compose.yaml" "$@"
}
```

本次发布顺序如下。已经运行的版本无需再次发布。

1. 检查七个现有服务、域名、磁盘、协议和连接。创建专属备份目录，备份原配置、站点和 Nginx 配置。使用 `docker exec postgres pg_dump -U postgres -d bydatabase -Fc` 输出到私有 im.dump，在无外网的 postgres:17.0 临时容器内执行 pg_restore 并核对五表。使用 mongodump 将 baiyun_im.chat_log 输出为 chat.archive.gz，做 gzip 校验及 mongorestore --dryRun，未向线上恢复或覆盖聊天。配置与数据备份只留在服务器。
2. `bash "$rel/release.sh" prepare` 将原配置合成独立副本，验证 Compose、Nginx 和迁移回滚。核对数据库目标与备份后 `bash "$rel/release.sh" apply` 提交结构、启动服务并验证入口，再重建 im-ws。此次先单独执行了迁移提交，随后 apply 再次运行时识别版本，验证了幂等。用户、社交和 IM 的六个旧 RPC/API 未重建。
3. `python3 "$rel/site.py" publish "$rel" "$bk"` 只适用于已备份且内容匹配的原 nginx-web 配置。保留单文件挂载的 inode，通过 nginx -t 后 reload，原子替换 index.html。当前已切换。此脚本拒绝覆盖已变化的站点，后续发布需使用新的版本目录并单独规划静态文件更新。
4. 确认公网、内部服务和数据后，在备份目录保存受保护的 runtime.tar.gz，并核对 SHA256SUMS。更新前另建新备份，不覆盖本次基线。

## 日常检查和恢复

```bash
bash "$rel/release.sh" status
dc ps
dc logs --tail 30 trade-rpc im-ws
curl -fsS https://im.heiyao.icu/api/game-account-info/page
(cd "$bk" && sha256sum --check --quiet SHA256SUMS)
```

日志只在受控终端查看。单服务维护可用 `dc restart trade-api`，主动停止及恢复用 `dc stop trade-api`、`dc start trade-api`。更新环境变量后应使用 `dc up -d --no-deps --no-build --force-recreate promotion-rpc` 等对应命令。502 先看容器状态、端口和 Docker 网络。未登录 401 正常，登录后持续 401 核对四处 Auth.AccessSecret 是否一致。WS 未推送核对 AllowedOrigins、AccountRpc、监听连接和持久化通知。不要用清空卷或重建 IM 库排障。

若发生故障，先停止新交易并核实待处理订单，保留订单表、密钥及必要的超时处理。确认站点仍为本次发布后依次执行 `python3 "$rel/site.py" revert "$rel" "$bk"` 和 `bash "$rel/release.sh" rollback`。前者恢复原入口与代理，后者恢复原 im-ws 并停止新服务。不会删表。恢复数据库应先在隔离实例对账，避免覆盖切换后的用户及聊天。未在生产执行整站回退。

## 本次结果

14 个常驻服务运行，新增服务及 WS 检查时重启计数 0。PostgreSQL 五表按 ID 排序逐表导出计算摘要，部署前后完全一致。用户 6,748、好友 904、申请 453、群 1、群成员 6。MongoDB 部署前估计数和部署后精确计数均为 5,122,237。黑曜 8 张业务表均为 0，另有 hy_schema_versions 版本记录。公网首页及分页 200，9 个受保护入口 401，Chrome 390 和 1366 像素站内登录入口通过。未在生产用真实用户执行写入测试。备份同机存放，尚无异机灾备验证。
