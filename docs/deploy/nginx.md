# im.heiyao.icu Nginx站点

2026-10-20：按用户给出的新域名生成 `components/nginx/im.conf`。这是需要放在现有http块中的站点片段，不是完整nginx.conf。没有修改服务器，也未创建独立8090站点；上一轮中断前的临时8090方案已移除，以新域名为准。

## 作用与环境

沿用用户已有nginx-web容器（nginx:1.23.4，host网络、restart:always），保留heiyao.icu和lk.heiyao.icu两站；新域名静态文件来自/data/nginx/html3，三个API分别转发宿主机8888/8889/8891，/ws转发8890。需要现有七后端Compose正常运行，见[后端部署](backend-compose.md)。镜像标签沿用用户配置，不表示已核验其维护状态。

用户曾反馈frpc占用80/443，必须先明确入口分工并释放Nginx需要监听的地址/端口；新增域名不能解决端口冲突。本文不停止frpc或更改穿透拓扑。如果frpc必须监听公网80/443，需要另外设计其到Nginx的转发，不能直接执行本方案并宣称成功。

## 文件和配置

1. 域名DNS解析到实际提供入口的服务器；不要沿用不属于本机的AAAA记录。
2. 上传web/dist的内容到/data/nginx/html3，确保index.html和assets直接位于该目录内。
3. 上传仓库components/nginx/im.conf到服务器/data/nginx/conf/im.conf。
4. 准备覆盖im.heiyao.icu的有效证书及私钥，放到/data/nginx/cert/im.heiyao.icu.cer与im.heiyao.icu.key。已有主域名证书只有明确包含此子域名或匹配通配符时才可复用；若文件名不同，应同步修改im.conf路径。未代申请/核验任何证书。

在现有/data/nginx/conf/nginx.conf的http块内部添加一行，和已有server块同级：

```nginx
include /etc/nginx/conf.d/im.conf;
```

只include一次。不要把该行放在events内或某个server内。无需修改现有两个站点的root/API配置。

在/data/by/docker-compose.yml的nginx-web.volumes保留原条目，再增加：

```yaml
      - /data/nginx/html3:/usr/share/nginx/html3:ro
      - /data/nginx/conf/im.conf:/etc/nginx/conf.d/im.conf:ro
```

继续使用network_mode:host，因此代理地址为127.0.0.1的宿主机发布端口。根项目Compose中的RPC端口不用于HTTP代理；不要将本IM请求发送到旧站点21200或lk站点8080。

WS服务正式配置apps/im/ws/etc/im.yaml加入：

```yaml
AllowedOrigins:
  - "https://im.heiyao.icu"
```

如仍需本机开发，可保留原localhost项；来源不是wss地址或/ws路径。所有JWT校验服务和签发方密钥保持一致。前端根据HTTPS站点自动使用wss://im.heiyao.icu/ws，不需重新编译域名。

## Ubuntu部署步骤

执行前备份/data/nginx/conf/nginx.conf及/data/by/docker-compose.yml，保留原html3发布包。确认上述文件存在、证书可读、80/443占用已处理。新增挂载需要重新创建容器，仅reload不会应用Compose挂载。

```bash
cd /data/by
docker compose config --quiet
# 使用相同挂载做语法检查，不启动监听服务；成功后再替换运行容器。
docker compose run --rm --no-deps nginx-web nginx -t
docker compose up -d --no-deps --force-recreate nginx-web
docker logs --tail=50 nginx-web

cd /data/baiyun
docker compose restart im-ws
```

原网站会在Nginx重建时短暂中断。只改已有站点内容无需重启；只改nginx配置且未改变挂载时先nginx -t再nginx -s reload即可。上传工具若把宿主机整个目录替换，旧bind mount可能仍引用旧目录，重建后重新检查文件内容。

## 验证与排错

```bash
docker exec nginx-web nginx -t
curl -I https://im.heiyao.icu/
curl -i https://im.heiyao.icu/api/social/groups
curl -i https://im.heiyao.icu/api/im/groups/1/messages
```

期望首页200，两个无JWT接口401而不是404/502。浏览器登录后Network中/ws握手101、聊天连接正常，再验证群发送和历史。未执行这些服务器命令；本地仅检查文件结构/引用，不能替代nginx -t、DNS/TLS和真实业务验收。

bind Address already in use先查ss及frpc来源；证书加载失败查文件/挂载；502查后端发布端口；WS403查真实Origin；新首页未显示则比较宿主机与容器index.html以及浏览器缓存。

## 数据与回退

本组件只提供静态文件与转发，业务数据仍在MySQL/Mongo。证书保留原挂载目录，不提交私钥。回退时恢复nginx.conf/Compose备份及旧html3包，检查配置后重建应用原挂载；不删除数据库卷或原有站点文件。日志沿用已有/data/nginx/log挂载。


## 2026-10-21：WS约2020连接后握手超时

用户提供服务器实际输出：worker_processes auto、worker_connections 1024；nginx-web与im-ws内新shell的ulimit -n均1024，Nginx错误日志多个worker连续accept4() failed (24: Too many open files)。已确认Nginx进程耗尽可用文件描述符；不是已证明服务器只能承载2020在线。若实际4个worker，每条反向代理WS占客户端与上游两条连接，4×1024÷2约2048，与平台吻合，但仍须核对实际worker数和进程限制。

建议用户停止本轮负载，备份宿主机/data/nginx/conf/nginx.conf及两个所属Compose文件。nginx.conf在main层设置worker_rlimit_nofile 65535，events内将worker_connections改16384（保留原配置其他项）。nginx-web所属基础设施Compose及/data/baiyun/docker-compose.yml的im-ws服务，各在服务层增加：

```yaml
ulimits:
  nofile:
    soft: 65535
    hard: 65535
```

这只是抬高资源上限，不保证6000连接通过。不要把ulimits放进服务etc YAML，或在docker exec的临时shell中执行ulimit作为持久修复。先在nginx-web所属Compose目录docker compose config --quiet，并docker exec nginx-web nginx -t检查；再docker compose up -d --force-recreate --no-deps nginx-web。业务目录/data/baiyun执行docker compose config --quiet及docker compose up -d --force-recreate --no-deps im-ws。重建Nginx会短暂影响同容器所有站点，WS会断开；只restart不能应用Compose新增限制。保留原挂载、网络、环境与服务配置，不down整个项目。

验证实际进程而非仅新shell：docker exec nginx-web sh -c 'for p in /proc/[0-9]*; do case "$(cat "$p/comm" 2>/dev/null)" in nginx) echo "$p"; grep "Max open files" "$p/limits";; esac; done'；另docker exec im-ws sh -c 'grep "Max open files" /proc/1/limits'（先确认该镜像PID1确实为服务）。Go运行时可能主动提升软限制，因此新shell的1024不能单独证明Go服务进程上限为1024。修改后逐档2000/4000/6000复测，使用新的时间范围查看Nginx错误日志。

正式WS handler握手后持续ReadMessage直到断开，因此本次集中打印约370秒GET /ws slowcall更接近整条连接生命周期，不能解释为370秒握手延迟；以压测端握手指标和Nginx错误为依据。

本轮只读排查并提供操作，未修改仓库Compose/运行配置或服务器，修复与复测待用户。依据：[Nginx连接与资源限制](https://nginx.org/en/docs/ngx_core_module.html#worker_connections)、[Compose ulimits](https://docs.docker.com/reference/compose-file/services/#ulimits)。


2026-10-21用户验证：docker exec nginx-web新shell ulimit -n=65535；im-ws /proc/1/limits中Max open files软/硬均65535。确认WS主进程限制已调整、Nginx新进程继承值已提高；尚未提供nginx -T中worker_connections/worker_rlimit_nofile及实际worker limits，也未提供新一轮在线结果，不能记6000通过。下一步核对Nginx有效配置后逐档复测。
