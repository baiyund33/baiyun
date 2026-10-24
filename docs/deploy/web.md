# Web 前端部署与 API 转发

## 2026-10-14 历史API接入

Vite新增/api/im→http://127.0.0.1:8891，修改后重启开发服务器。历史页面依赖IM RPC8082和IM API8891已运行、JWT密钥一致；数据库仍由RPC访问。生产站点在既有host网络及8891可达前提下增加：

```nginx
location /api/im/ {
    proxy_pass http://127.0.0.1:8891;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
}
```

保留原请求路径及查询参数，容器网络须改成实际API地址。服务器配置尚未修改或验证，IM API/RPC Docker部署仍待准备。历史502检查8891及API日志，RPC超时检查8082/云etcd，401检查会话与签名密钥；不输出凭据。回退保留上一版静态产物及代理配置，不删Mongo数据。本轮只有前端类型/打包检查通过，没有启动服务或运行接口测试。详见[IM API](im-api.md)。

## 2026-10-13 聊天接入

开发代理新增 `/ws` → `http://127.0.0.1:8890`，启用 `ws:true`、保留浏览器Origin；修改后重启Vite。前端使用同源路径，HTTP页面使用ws、HTTPS页面使用wss。需启动最新im WS及其social RPC依赖，WS来源白名单包含实际前端Origin，JWT密钥与用户API一致。

生产站点需在现有Nginx server块补充以下配置（沿用本文host网络且8890可从宿主机访问的前提）：

```nginx
location = /ws {
    proxy_pass http://127.0.0.1:8890;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_read_timeout 90s;
}
```

保留原Origin及Sec-WebSocket-Protocol请求头，不在日志中记录登录子协议令牌。独立容器网络须将地址换为实际WS服务地址。此片段尚未写入服务器或验证；服务器WS容器部署仍待准备。生产HTTPS证书沿用站点配置。代理错误查看站点与WS日志，握手401检查登录，403检查Origin；不要打印请求令牌。

本轮仅TypeScript与Vite打包通过，没有接口/浏览器测试或服务器操作。回退时恢复上一版静态资源及站点配置，不删除中间件数据。功能见 [前端单聊](../development/web-chat.md)。

2026-10-05：前端构建已验证，服务器静态站点和反向代理配置待部署。本轮没有新增中间件镜像、修改Docker Compose或执行服务器操作。

## 作用与配置

web/vite.config.ts 开发代理：/api/user → http://127.0.0.1:8888；/api/social → http://127.0.0.1:8889。对应 apps/user/api 和 apps/social/api，用户登录签发的JWT用于好友API。密钥只由后端保存，不放入前端配置或构建产物。

前置：MySQL、etcd可用，用户RPC8080、好友RPC8081、用户API8888、好友API8889启动且调用正常。组件说明：[MySQL](mysql.md)、[etcd](etcd.md)。这些端口依据当前本机配置，服务器Compose的social部署尚未准备。

## 本地构建和联调

PowerShell，从 E:\code\baiyun\web 执行 npm install、npm run dev，浏览器访问 http://localhost:3000。本轮复用已有依赖，不执行安装；TypeScript/Vite构建和模拟浏览器测试通过，实际用户API→好友API→RPC联调待验证。

生产运行 npm run build，将 dist 中的静态资源部署到Nginx站点。Vite开发代理不随dist部署。

## 服务器反向代理

现有服务器Nginx使用host网络时，可以在实际站点 server 块中使用如下配置，前提是两个API已经映射到宿主机的对应端口：

```nginx
location /api/user/ {
    proxy_pass http://127.0.0.1:8888;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
}
location /api/social/ {
    proxy_pass http://127.0.0.1:8889;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
}
```

proxy_pass不追加URI，保留后端实际路径。若Nginx改为独立容器网络，127.0.0.1指向Nginx自身，必须按实际部署网络改用API服务地址；不直接套用本例。站点静态root和HTTPS证书沿用实际部署，本轮未修改服务器nginx.conf。

## 验证与排错

上线前在服务器按实际Nginx运行方式验证配置；从网页登录，向已有用户发送申请，再核对数据库记录。记录真实HTTP状态和请求路径，避免输出JWT或密码。好友申请502通常检查8889映射和API进程；401检查登录有效期和两API密钥；RPC连接失败检查etcd发现地址可达。

前端不保存业务数据，账户/申请在数据库持久化；发布前保留上次dist用于回退。服务器发布、HTTPS及真实联调尚未执行。
# 2026-10-08 本机启动验证

本轮复用已运行Vite（localhost:3000，监听::1），从根目录启动user RPC8080、social RPC8081、user API8888、social API8889，端口均监听。各新后端进程使用NO_PROXY=*避开gRPC代理；没有修改仓库连接YAML或用户持久环境。实际页面200，通过Vite的/api/user/ping返回200，social查询/删除无JWT返回401中文JSON。这里只确认本机启动和只读/无令牌响应，不代表生产Web部署或真实好友删除验证完成。临时启动日志与进程记录见 [单向删除好友开发记录](../development/social-friend-delete.md)。


## 2026-10-20群界面
导航新增群模块，创建/邀请/成员/退出/解散复用/api/social，群历史复用/api/im，群消息仍走/ws；不增加代理或端口。发布需重新构建dist并同步升级5个相关Go服务及社交MySQL表。生产Compose/Nginx未在本轮补齐，不把前端构建当服务器部署。具体步骤见[群聊前端与验收](../development/groups/05-web-and-verification.md)。

## 2026-10-20前端生产打包

用户授权打包，web目录使用已安装Node执行typescript/bin/tsc --noEmit，再执行vite/bin/vite.js build，两步成功。输出web/dist/index.html及assets，61模块；静态检查index.html引用的CSS/JS均存在，共3个文件。未上传服务器或改Nginx。

上传时使用web/dist目录中的全部内容作为站点根目录文件；不需要上传node_modules或源码来运行静态站点。生产包使用同源/api/user、/api/social、/api/im及/ws，Vite的server.proxy只在开发时生效，服务器必须用Nginx按本文转发API与WebSocket。WS AllowedOrigins填写实际前端站点来源；HTTPS页面自动使用WSS。生产部署/真实浏览器验收仍待执行。

## im.heiyao.icu站点

用户现指定前端部署在/data/nginx/html3、域名im.heiyao.icu。当前生成片段为components/nginx/im.conf，需在已有nginx.conf的http块include，并新增html3和片段挂载。完整步骤见[域名站点部署](nginx.md)。不替换已有两个站点，暂未服务器部署；frpc占用80/443仍待处理，DNS/证书/AllowedOrigins及nginx -t为前置。

## 2026-10-20 HTTP压测工具页发布

此处为旧浏览器工具的发布说明：当前路径已移至/loadtest/browser；默认/loadtest改为Go直连工具，要求本机Vite与Go引擎，不能只上传dist便在生产站点控制引擎。旧浏览器工具可随web/dist全部内容上传/data/nginx/html3，已有try_files回退可服务/loadtest/browser，无需新增后端代理。同源登录后直接打开该路径。只读查询仍产生实际负载，由使用者手动开始；本轮未实际压测/上传或变更Nginx。

指标口径、限制与前端验证见[HTTP压测页面](../development/http-loadtest-page.md)。这是第一版完成后的工具扩展，不表示此前服务器验收失效。

## 本地前端访问已部署服务器（2026-10-20）

用户授权将web/vite.config.ts三组HTTP代理/api/user、/api/social、/api/im改为https://im.heiyao.icu。本地localhost登录与HTTP压测由Vite转发服务器，不用修改远端CORS；退出旧本机会话后重新登录。/ws仍为原本机8890，不属于本次HTTP测试。仅开发server.proxy生效，生产dist不需重新生成；若Vite未自动重启，在web目录npm run dev。配置加载核对通过，未实际压测服务器。

## 本地WS压测工具页面

新增/loadtest/ws并从HTTP压测页进入；实际压测由本机Go-mode dashboard执行，不由浏览器建立大量连接。Vite新增/ws-loadtest-control→127.0.0.1:19090的仅开发期控制代理，不指向业务服务器。默认目标站点https://im.heiyao.icu，后端HTTP/WS从Go直接连接。该控制API不应加入生产Nginx或公开端口；即使上传最新dist，仍需本地开发站点+本机引擎使用。

本次Vite67模块构建完成，dist入口index-Dy566KSG.js/index-S2XcwaRW.css；Go引擎已空闲启动并通过本地控制/页面检查，未实际施压。参数和真实数据影响见[WS压测页面](../development/ws-loadtest-page.md)，启动/端口/停止见[本机引擎](ws-loadtest-control.md)。
