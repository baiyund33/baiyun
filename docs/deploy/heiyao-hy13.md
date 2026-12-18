# HY-13 黑曜全屏首页发布

2026-12-18 将全屏夜景、独立账号市场、持续流光和原白云登录页发布至同一站点。入口为[首页](https://im.heiyao.icu/)、[账号市场](https://im.heiyao.icu/?view=market)和[登录](https://im.heiyao.icu/?view=login)。后端沿用 [HY-09](heiyao-hy09.md) 的 Compose 组合配置。

## 版本与回退

Windows 仓库根目录执行 `npm.cmd run build --prefix web-market`。发布包只包含 `web-market/dist` 和沿用的 [site.py](../../deploy/hy10/site.py)。使用已核对主机身份的 SSH 上传。核对压缩包与新入口 SHA-256 后，脚本先安装新资源，再原子替换 `/data/nginx/html3/index.html`，保留旧资源。

- 发布目录 `/data/baiyun-releases/hy13-20261218-062334`，包名 `frontend.tar.gz`。包 SHA-256 为 `2917f3ba360b07f5bd6d24d58e0828ab578d4c0319946d9d5f960558276cea12`，新入口 SHA-256 为 `55357f02b9302f07fc22be751d4f49ec120ac55becbc5a58d0a12517148097ee`。
- 备份目录 `/data/baiyun-backups/hy13-20261218-062334`，包含发布前入口 `index.before`、数据和服务核对记录及 `SHA256SUMS`。既有 HY-09 数据备份保留。

以下命令已在服务器 Bash 执行。

```bash
release=/data/baiyun-releases/hy13-20261218-062334
backup=/data/baiyun-backups/hy13-20261218-062334
python3 "$release/site.py" publish "$release" "$backup" --expected "$(cat "$backup/index.sha256.before")"
docker exec nginx-web nginx -t
```

回退时使用同一组变量执行 `python3 "$release/site.py" revert "$release" "$backup"`。脚本先确认当前入口仍属于 HY-13，再恢复 HY-10。发布和回退已在服务器临时目录演练，生产部署未调用回退。

## 验证与数据

- `node tests/hy13/public.cjs` 检查全屏首页、独立目录、历史跳转、流光暂停与减少动态效果、原登录页和返回市场。9 个受保护入口对匿名请求返回 401。生产浏览器测试没有提交登录或注册请求。
- 切换前后核对了 14 个后端服务及容器运行状态、Nginx 配置摘要、PostgreSQL 14 张表的行数和内容摘要、MongoDB 聊天记录精确计数，结果一致。用户 6,748 个，聊天记录 5,122,237 条，黑曜 8 张业务表仍为空。
- 发布没有运行数据库迁移，也没有重启后端容器。

## 2026-12-18 前端更新

本次上线首页高清星空背景、流星、底部全屏背景、账号市场雪山背景、筛选与空状态调整、交易规则入口，以及黑曜登录与注册品牌。前端在仓库根目录用 `npm.cmd run build --prefix web` 构建。

- 发布目录 `/data/baiyun-releases/hy13-frontend-20261218-070500`，备份目录 `/data/baiyun-backups/hy13-frontend-20261218-070500`。包 SHA-256 为 `407aa959e79eb0a00fc7543c4eb32a8d09d64b38d31d695840a0269bd3326f91`，新入口 SHA-256 为 `bfb16de474774245c7f804c1bbb47c519074da45a06cb68b278168a125b0c058`。
- 在服务器临时目录使用本次压缩包演练发布与回退。正式发布复用 `site.py`，核对线上旧入口哈希后原子替换静态入口，原静态资源保留。若需回退，执行下面命令恢复本次切换之前的 HY-13 入口。

```bash
release=/data/baiyun-releases/hy13-frontend-20261218-070500
backup=/data/baiyun-backups/hy13-frontend-20261218-070500
python3 "$release/site.py" revert "$release" "$backup"
```

- `docker exec nginx-web nginx -t` 通过。公网 HTTPS 校验入口与 12 个静态资源均与发布包一致。Chrome 390 和 1366 像素宽验证首页、流星暂停与减少动态效果、市场、刷新、交易规则、注册直达和登录品牌。验收只读，未提交认证或商品请求。
- 验收环境的代理链路一度超时。使用同一公网域名直连已核对的发布主机，保留正常 TLS 校验，复跑 `tests/hy13/public.cjs` 的桌面与手机浏览器流程通过。9 个受保护入口匿名请求返回 401。
- 切换前后的 14 个应用容器身份和启动时间、Nginx 配置摘要、PostgreSQL 14 张表内容摘要及 MongoDB 聊天记录精确计数均一致。未运行迁移或重启容器。

## 2026-12-18 十二条流星轨迹上线

用 `npm.cmd run build --prefix web-market` 构建首页扩展版。发布目录 `/data/baiyun-releases/hy13-meteors-20261218-071700`，备份目录 `/data/baiyun-backups/hy13-meteors-20261218-071700`。发布包 SHA-256 为 `0d5e63880636e8f63861586ee261dd0a5108315a3b43ee3f86835bbbdb423afe`，新入口 SHA-256 为 `33f45ab0ef28bc21faa252e4c8633b5d3a13a15470b8b4d7a93b94e01e0cdeb1`。

核对包和前后入口摘要后，在隔离目录演练发布与回退，再原子替换线上入口。旧入口和旧资源保留。若需回退，运行 `python3 /data/baiyun-releases/hy13-meteors-20261218-071700/site.py revert /data/baiyun-releases/hy13-meteors-20261218-071700 /data/baiyun-backups/hy13-meteors-20261218-071700`。

Nginx 配置检查通过，入口和 12 个资源通过服务器 HTTPS 字节校验。公网入口和 3 个更新资源的哈希一致，商品目录接口返回 200。公网 Chrome 在 390、1366 像素宽验证 12 条轨迹、暂停、减少动态效果、市场及登录。切换前后 14 个应用容器状态、Nginx 配置摘要、PostgreSQL 内容摘要和 MongoDB 聊天记录计数一致。

## 2026-12-18 登录界面更新上线

本次上线首页透明顶栏、登录与注册山湖背景、稳定的认证卡片和睡猫动效。使用 `npm.cmd run build --prefix web` 构建，发布目录 `/data/baiyun-releases/hy13-auth-20261218-074500`，备份目录 `/data/baiyun-backups/hy13-auth-20261218-074500`。发布包 SHA-256 为 `811cceddaa053dd0b5f1feaccf44235e9e1cfe02b21a36bba6c002c23a9b07f5`，新入口 SHA-256 为 `3be22859ff623326f8ba9f7df17a2235989bd2bfe9aa6dd83b75bfd98ad2d2b0`。

在隔离目录验证发布和回退后原子替换线上入口。上一版入口和资源已保留。如需回退，运行 `python3 /data/baiyun-releases/hy13-auth-20261218-074500/site.py revert /data/baiyun-releases/hy13-auth-20261218-074500 /data/baiyun-backups/hy13-auth-20261218-074500`。

Nginx 配置检查通过，服务器 HTTPS 校验入口和 15 个资源，公网入口哈希与发布包一致，商品目录接口返回 200。发布前后 14 个应用容器状态、PostgreSQL 内容摘要、MongoDB 聊天计数和 Nginx 配置摘要一致。

公网 Chrome 在 390 和 1366 像素宽验证首页顶栏、流星、市场、认证页背景、睡猫播放与减少动态效果、卡片尺寸稳定及注册直达。测试全程只读，未提交认证请求。

## 2026-12-18 睡猫重播修复上线

`npm.cmd run build --prefix web` 通过。发布目录 `/data/baiyun-releases/hy13-pet-replay-20261218-075000`，备份目录 `/data/baiyun-backups/hy13-pet-replay-20261218-075000`。包 SHA-256 为 `57970ce7d4b19b8f06f2d8ef6731ce91822ba68116ebe836bfcee75e39769d40`，新入口 SHA-256 为 `4d0c87dae86196908ec1f3cb92cc6cda9212d5c8f45d305ae5d77338ae74971d`。

发布与回退演练通过后原子切换入口。旧入口和资源保留。回退命令为 `python3 /data/baiyun-releases/hy13-pet-replay-20261218-075000/site.py revert /data/baiyun-releases/hy13-pet-replay-20261218-075000 /data/baiyun-backups/hy13-pet-replay-20261218-075000`。

Nginx 配置、服务器入口和 15 个静态资源校验通过，公网入口哈希与发布包一致。发布前后 14 个应用容器状态、Nginx 配置、PostgreSQL 内容摘要和 MongoDB 聊天记录计数一致。

公网 Chrome 在 390 和 1366 像素宽各点击三次，逐次对比截图确认画面帧在变化。首次播放完成后再次点击与播放过程中再次点击均重播，动画文件每页只请求一次。减少动态效果模式保持静态，注册切换时移除小猫。验收未提交登录或注册。

## 2026-12-18 模拟账号市场上线

本次发布增加独立只读页面 `/?view=demo`，正常账号市场提供入口。使用 `npm.cmd run build --prefix web` 构建。发布目录 `/data/baiyun-releases/hy13-demo-market-20261218-080000`，备份目录 `/data/baiyun-backups/hy13-demo-market-20261218-080000`。包 SHA-256 为 `380bb4fde73f465cc39e10d4eb7018154631e2641361773b9827d7ac6a00caa9`，新入口 SHA-256 为 `deba6fe7f660a9f2640ec675891dde41d8def9be0ad67191c1fec7572d545f1f`。

在独立目录演练发布和回退后原子切换入口。回退命令为 `python3 /data/baiyun-releases/hy13-demo-market-20261218-080000/site.py revert /data/baiyun-releases/hy13-demo-market-20261218-080000 /data/baiyun-backups/hy13-demo-market-20261218-080000`。

Nginx 配置检查通过。切换前后 14 个应用容器、Nginx 配置、PostgreSQL 内容摘要和 MongoDB 聊天记录计数一致，未创建生产用户或商品记录。

入口和 30 个静态资源通过服务器 HTTPS 字节校验，公网入口哈希与发布包一致。公网 Chrome 390、1366 像素宽验证 1000 条记录、11 张分类配图、关键词与分类、价格排序和分页，模拟专区无业务 API 请求。普通商品目录仍为 0 件。

## 2026-12-18 模拟商品并入账号市场

账号市场 `/?view=market` 展示原有 1000 条只读样例。独立页面入口已删除，旧 `/?view=demo` 地址会替换为账号市场地址。账号市场没有在售商品时默认显示样例，有在售商品时优先展示业务商品。

`npm.cmd run build --prefix web` 通过。发布目录 `/data/baiyun-releases/hy13-market-samples-20261218-080200`，备份目录 `/data/baiyun-backups/hy13-market-samples-20261218-080200`。包 SHA-256 为 `63f209b6d64e5e7e126d8fcf459e261e5091afaa2d7358a8edc78f0e93b40d02`，新入口 SHA-256 为 `8ca6314968b9dccc54c5267fbb857fcd28a57420e30c0f8837360ec42fa5eee2`。

已演练发布和回退并原子切换线上入口，发布前后 14 个应用容器、Nginx 配置、PostgreSQL 内容摘要与 MongoDB 计数一致。如需回退，执行 `python3 /data/baiyun-releases/hy13-market-samples-20261218-080200/site.py revert /data/baiyun-releases/hy13-market-samples-20261218-080200 /data/baiyun-backups/hy13-market-samples-20261218-080200`。

公网入口与发布包一致，Nginx HTTPS 核对 28 个资源通过。公网 Chrome 390、1366 像素验证旧地址转向、市场中的 1000 条样例、筛选、排序、分页及在售目录切换。未写入业务数据。

## 2026-12-18 测试卖家与在售数据

按用户授权，通过现有注册、登录及商品发布 HTTP 接口创建 1000 个测试卖家和 1000 条模拟交易商品。号码使用 `00026000000` 至 `00026000999` 的合成号码，昵称各不相同并带有测试标识。商品通过卖家令牌发布，标题和描述注明模拟交易。发布前使用 `pg_dump -Fc` 备份数据库并通过 `pg_restore -l` 校验归档。备份、批次清单、执行脚本及已完成 ID 记录位于服务器私有目录 `/data/baiyun-backups/hy13-seed-20261218-081500`。

先验收一组账号登录和商品发布，再通过四个并发工作线程完成其余记录。最终查询核对 1000 个独立用户 ID、昵称、1000 个在售商品 ID、卖家归属、分类、金额、描述、图片和亮点。原有用户表记录（排除本批次）、其他业务表、MongoDB 计数和应用容器摘要与发布前基线一致。

前端使用 `npm.cmd run build --prefix web` 构建，撤销样例切换功能。发布目录 `/data/baiyun-releases/hy13-seeded-market-20261218-081700`，备份目录 `/data/baiyun-backups/hy13-seeded-market-20261218-081700`。包 SHA-256 为 `87ddef4ecba04304f4bf2df7e75f2cc75eb227364528f6a5e68a408088ec7f34`，新入口为 `5bee254ef6a76d2a07e337faa86afc1202d6584daececc4485f0759f7499e72c`。回退演练、原子发布、Nginx 配置与入口、26 个资源的 HTTPS 校验均通过。前端回退命令为 `python3 /data/baiyun-releases/hy13-seeded-market-20261218-081700/site.py revert /data/baiyun-releases/hy13-seeded-market-20261218-081700 /data/baiyun-backups/hy13-seeded-market-20261218-081700`。回退静态入口不删除已创建的测试账号和商品；批次清单保留供授权的后续清理。

公网 `/api/game-account-info/page` 返回 1000 件在售商品。Chrome 在 390 和 1366 像素宽验证正常目录、王者荣耀分类的 91 件商品、图片解码和商品详情，未发起订单等写入。
