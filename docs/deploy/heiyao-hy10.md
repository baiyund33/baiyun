# HY-10 黑曜前端发布

2026-12-17 将原黑曜商城和原白云登录页作为同一份前端发布到 [im.heiyao.icu](https://im.heiyao.icu/)。首页入口是 `/`，登录入口是 `/?view=login`。后端维护继续参照 [HY-09](heiyao-hy09.md) 的 Compose 组合配置。

## 发布范围

Windows 本机执行 `npm.cmd run build --prefix web-market`。构建包由 `web-market/dist` 下的入口与资源，以及 [site.py](../../deploy/hy10/site.py) 组成。服务器使用 HY-09 已有的 Ubuntu 和 nginx-web 容器，站点资源目录为 `/data/nginx/html3`。商品、登录、订单和 WebSocket 使用现有同源代理配置。

- 发布目录 `/data/baiyun-releases/hy10-20261217-091611`。
- 备份目录 `/data/baiyun-backups/hy10-20261217-091611`，保留旧入口 `index.before` 和发布前后的数据及运行状态校验。
- 包内 `frontend.tar.gz` 的 SHA-256 为 `40e7f7e827124ff537e82fdb20da72e9361cdadc16c290081349a8cb817a2c81`。线上首页入口 SHA-256 为 `bbe3f02cd7de2afc44af993002b3b9d5e36f4f7440c19651f19256e1542d71a4`。

## 切换与回退

发布时先通过已校验主机身份的 SSH 传输压缩包。在新的版本目录核对包 SHA-256 后解压，检查现有站点入口的 SHA-256。以下命令对应本次版本，已在线上执行。每次新建版本和备份目录，再将当次入口校验值交给 `--expected`。

```bash
release=/data/baiyun-releases/hy10-20261217-091611
backup=/data/baiyun-backups/hy10-20261217-091611
python3 "$release/site.py" publish "$release" "$backup" --expected 346b0a337223e2842ee17677efadab86289419d2a05532abb35b89ce94379664
docker exec nginx-web nginx -t
```

脚本检查旧入口、静态资源完整性和文件名碰撞。先安装新资源，再原子替换入口。旧资源继续供已打开的页面使用。若需要恢复本次发布前的首页，在服务器 Bash 中使用同一组变量执行 `python3 "$release/site.py" revert "$release" "$backup"`。回退前脚本检查当前首页仍为本次发布版本。切换、陈旧入口保护与回退已在服务器隔离目录演练。数据库与容器无需参与静态回退。

## 验证

- `node tests/hy09/public.cjs` 在公网检查首页素材、游戏分类、原登录页、登录表单校验、注册入口和返回商城，覆盖 Chrome 390 与 1366 像素。9 个受保护入口对匿名访问返回 401。生产验证没有提交登录或注册请求。
- `.\tools\market-local\start.ps1 -Browser` 在隔离环境通过 393 项接口检查与三条浏览器流程，覆盖注册、真实登录、商品咨询、优惠券和模拟下单。
- 14 个后端服务的运行容器、启动时间、重启计数，以及 Nginx 配置摘要均一致。PostgreSQL 14 张表的行数与内容摘要一致，含 6,748 个用户。MongoDB 精确计数部署前后均为 5,122,237。没有执行数据库迁移。
