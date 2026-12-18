# IM WebSocket 本地运行

> 黑曜已上线。生产操作以 [HY-09 发布与回退](heiyao-hy09.md) 为准，重建 im-ws 需加载组合配置。

2026-12-17 [黑曜站内消息与单站启动](market.md#已有-im-服务接入)已验证。普通 IM 可选设置 AccountRpc 启用咨询，保留好友及群权限。仅轻量演示使用 InquiryOnly。设置 BAIYUN_IM_TRADE_DSN 从 PostgreSQL 订阅订单变化，核实收件人后推送至其普通与咨询连接，配置及排错见[交易通知](market.md#模拟交易与消息)。

2026-10-20部署补充：新增apps/im/ws/Dockerfile及根Compose的im-ws，发布8890，依赖social-rpc，etc/im.yaml只读挂载。NO_PROXY=*显式提供，正式Origin/Mongo/SocialRpc由用户配置。镜像与服务器运行尚未验证，见[七后端Compose](backend-compose.md)及[Web转发](web.md)。

当前状态（2026-10-20）：基础群聊和单聊已读代码已接入并完成本地构建/模拟检查；群MySQL建表、相关后端重启及真实账号验收待执行。最新入口见[群聊运行文档](../development/groups/05-web-and-verification.md)，下方较早日期记录保留为历史。


## 2026-10-19来源校验排错

当前正式配置`AllowedOrigins`只包含`http://localhost:3000`。本地页面应从该地址打开；`http://127.0.0.1:3000`是不同的浏览器来源，即使访问的是同一台电脑，也会被当前白名单拒绝。Vite保留浏览器Origin，不应通过关闭来源检查来解决。

本次八服务正常监听，前端根路径HTTP200，但用户从127地址发起的WS握手返回403，说明“页面能打开”不代表来源校验通过。当前鉴权失败返回401，来源拒绝返回403。改用`http://localhost:3000/`后需重新登录，因为localStorage按来源隔离。该地址已验证HTTP200，真实账号WS重连待用户确认；未修改运行配置、未执行账号或数据库测试。

以下保留历史运行记录；旧记录中的临时配置和未实现状态以当前代码及最新任务交接为准。

云etcd修正后再次重启（2026-10-12）：WS8890 PID23336、社交RPC8081 PID40872，其余三后端一起重启清除旧发现状态；前端复用。当前WS临时配置位于C:\Users\29417\AppData\Local\Temp\baiyun-etcd-fixed-20261012-234009\im-runtime.yaml，原文件第15行引号仍待用户修正。成功日志stderr空，WS401，用户API调用链经一分钟同步后仍200。未运行Playwright或实际权限请求，源配置不要因此误认为已修复。

2026-10-12权限版本启动排错：源im.yaml第15行Hosts地址存在不配对末尾双引号，启动报unknown port（2379后附引号），不是已确认云etcd故障。保持源配置未改，授权重启时临时副本修正为成对引号，当前WS-f为C:\Users\29417\AppData\Local\Temp\baiyun-permission-20261012-232453\im-runtime.yaml，8890 PID27588启动成功；社交RPC8081 PID39740。用户应将源地址改为完整成对引号或不带引号的合法YAML，再重启使用原配置。临时副本含运行凭据，不提交或分享；正式配置修正并切换服务后可删除该临时副本。成功日志im-ws-retry.stderr.log/social-rpc.stderr.log空，WS401验证通过，不代表好友权限查询人工测试已完成。

2026-10-12权限接入后新增依赖：当前WS初始化SocialRpc客户端，运行YAML沿用social API的云etcd发现配置（Key social.rpc）。启动前确保etcd可达、social RPC8081已注册，登录所需user API/RPC仍按原依赖启动。之前启动的WS进程不自动加载新配置/代码，权限调用仍未实现或实测。仓库im.example.yaml缺SocialRpc段，待补占位模板，不能假定新克隆配置完整。新增依赖复用已有etcd，无新容器；配置问题先检查Hosts/Key与social RPC注册，遵循既有NO_PROXY排错步骤，不修改为本机etcd。

2026-10-12最新运行：用户授权重启后端并启动前端，WS8890正在运行最新JSON解析版本，22项真实浏览器检查通过。健康空闲70秒仍存活，无Pong约60秒关闭且发送1001帧；超限仍1006。六服务stderr为空，日志目录C:\Users\29417\AppData\Local\Temp\baiyun-runtime-20261012-213722。协议请求现为toUserId/content文本JSON，旧纯文本测试不适用。真实登录与好友转发尚未验证，详见开发记录。

2026-10-12：仓库使用 `apps/im/ws/etc/im.example.yaml`，首次运行先复制为im.yaml并填写与用户API一致的JWT密钥；现有本机im.yaml保留且不再跟踪。示例占位值不能用于部署，详见 [项目准备](../../README.md)。

更新：2026-10-11，本机服务升级/回显已通过真实浏览器验证，尚无服务器Docker/Compose部署。

最新心跳验证：构建当前代码并在独立10412端口运行，Playwright14项检查通过；正常客户端70017ms仍存活，不回Pong的客户端60002ms关闭。每20秒Ping，收到Pong续期60秒。测试专用配置和密钥仅用于临时服务，不改项目配置/8890，测试服务已停止；原8890需要重启才能加载新代码。超限关闭1006仍待完善。详细命令和结果见 [开发记录](../development/im-websocket.md)。下方旧进程与无心跳记录为历史验证。

最新验证：Playwright+Edge真实连接8890与回显、鉴权拒绝401/来源403、消息限额、并发、60秒空闲断开和重连已验证；测试JWT在内存生成，不使用真实账号，不写数据库。超限和空闲断开code1006、wasClean=false，关闭握手待改善。脚本与结果见 [开发记录](../development/im-websocket.md)，下方“未发握手”描述原来状态。

运行状态更新：用户已自行启动WS8890（本轮PID30888），代理未重启；用户授权后代理启动全部user/social RPC与API，8080/8081/8888/8889均监听，实际用户API→RPC Ping200、social无令牌401。日志与清单在C:\Users\29417\AppData\Local\Temp\baiyun-runtime-20261011-061840，新RPC/API进程NO_PROXY=*，配置不变。WS登录回显仍未确认；下方“代理未启动WS”不代表当前WS未运行。

## 作用与配置

`apps/im/ws` 提供GET /ws，验证JWT后升级并回显消息，不存储或转发。入口im.go、配置etc/im.yaml，Name im、Host0.0.0.0、Port8890；Auth.AccessSecret与用户API相同，仅在本地配置，不输出令牌或密钥。AllowedOrigins当前仅http://localhost:3000，浏览器使用其他地址会被拒绝；更改来源时同步配置。

当前环境Windows PowerShell、根Go模块go1.26.7；go.mod使用go-zero1.10.3、JWTv4.5.2、gorilla/websocket v1.5.4-0.20250319132907-e064f32e3674。具体安装以本机为准。WebSocket库无需独立容器，也不依赖MongoDB。

## 构建与启动

根目录E:\code\baiyun，用户执行：

```powershell
go build ./apps/im/ws/...
go run ./apps/im/ws -f apps/im/ws/etc/im.yaml
```

正常配置监听8890，旧版本已实测；新心跳版本已在独立10412验证。WebSocket直接连接ws://localhost:8890/ws；持有有效登录令牌即可握手，若需登录则依赖user API/RPC及其已有中间件，见 [用户服务](user-docker.md)。前端开发在web目录npm run dev，登录页面http://localhost:3000。当前Vite未代理/ws，测试直接连8890。

## 验证与排错

浏览器从登录会话读取JWT，以子协议数组['baiyun',accessToken]连接，预期101和baiyun协议；发送文本应收到同文，随后close1000。不使用地址查询参数传JWT，不输出JWT。缺令牌/过期/签名错误401，来源不在白名单403。若200，核对实际运行的wsConnectHandler是否包含Upgrade；端口冲突可用Get-NetTCPConnection -LocalPort 8890 -State Listen定位，不能批量停止无关Go进程。前台日志查看启动终端，Ctrl+C停止服务，重新执行启动命令重启。

实测状态：当前代码构建与独立服务握手/心跳验证通过，报告见开发记录。代码限制消息64KiB、60秒未收到消息或Pong释放连接、写入10秒、握手5秒，升级后不再输出HTTP正文。

## 数据与后续部署

当前无消息落盘或数据卷，停止后连接消失；没有数据库迁移/备份操作。Ubuntu/Compose和反向代理wss部署待补齐，不能使用尚不存在的服务名执行部署命令。JWT只在握手时校验，心跳已验证，在线管理/转发和连接到期策略待开发。详见 [开发记录](../development/im-websocket.md)。

2026-10-14用户授权重启前后端：初查八端口均无旧监听进程；七后端Go build通过。隐藏启动user/social/im RPC（8080 PID31524、8081 PID1840、8082 PID21720）、user/social/im API（8888 PID3044、8889 PID27248、8891 PID8568）、WS（8890 PID26788）和Vite3000 PID4980。NO_PROXY=*仅Go子进程继承，未改持久环境。日志及清单C:/Users/29417/AppData/Local/Temp/baiyun-runtime-20261014-104822，指针TEMP/baiyun-runtime-current.txt。

WS首次启动失败：正式im.yaml中SocialRpc Etcd Hosts末尾多引号，导致发现地址含引号并超时。依据原配置只修一处引号写最新临时im-runtime.yaml并隐藏启动，保留最新Mongo配置；正式源YAML未改，需用户修该行后再切回。以实际-f临时路径识别WS。修正后stderr空，八端口均监听。社交RPC初期有单条bad resolver state日志，后续8081持续监听；未以此推断真实业务成功。

启动健康核对：前端HTTP200，IM API直接及Vite代理历史路由无JWT均401，说明代理/鉴权入口可达。未登录、未读写业务数据库、未运行Playwright或聊天历史功能测试。下一步用户刷新localhost:3000并打开好友聊天，验证历史/上滚；RPC/WS代码持久化与分页真实结果待用户确认。

2026-10-14再次授权重启：初查八端口均无旧监听，七后端Go build通过。隐藏启动user RPC8080 PID32148/social RPC8081 PID18396/im RPC8082 PID35340、user API8888 PID43764/social API8889 PID2440/im API8891 PID38688、WS8890 PID32652及Vite3000 PID41856。WS已能使用正式apps/im/ws/etc/im.yaml启动，不再使用临时配置；之前引号阻碍已不再复现。NO_PROXY=*仅新Go进程继承，未改业务/YAML/持久环境。前端HTTP200、八端口监听，API/WS/前端stderr空，社交RPC启动初期有单条resolver日志。日志清单baiyun-runtime-20261014-201920，TEMP/baiyun-runtime-current.txt指向该目录。未进行账号操作、业务数据库操作或Playwright测试；用户刷新localhost:3000继续验证。


## 2026-10-20群消息
既有8890/ws支持groupId文字消息；每次调用SocialRpc.GetGroupRecipients检查当前成员，Mongo保存group_<ID>后在当前单WS实例内广播，推送有界并发及context写锁等待限制。新WS示例补齐Mongo，实际WS配置未改，WS与IM RPC仍须连接相同Mongo业务库。最多100成员，消息每条最多1000字符；不提供多实例路由/全员已读/发送幂等。真实建表和群测试待执行，见[广播讲解](../development/groups/03-websocket-broadcast.md)。
