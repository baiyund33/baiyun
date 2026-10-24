# IM 历史查询 API 运行

2026-10-20部署补充：新增apps/im/api/Dockerfile及根Compose的im-api服务，发布8891、依赖im-rpc，只读挂载etc/im.yaml。安全示例已新增，ImRpc.Endpoints为im-rpc:8082；正式配置未修改。构建/地址/运行/回退与待验证状态见[七后端Compose](backend-compose.md)。下方旧日期“尚无Dockerfile”等为历史记录。

当前状态（2026-10-20）：基础群聊和单聊已读代码已接入并完成本地构建/模拟检查；群MySQL建表、相关后端重启及真实账号验收待执行。最新入口见[群聊运行文档](../development/groups/05-web-and-verification.md)，下方较早日期记录保留为历史。


## 2026-10-19 会话列表进度与验证

最新授权重启结果：Go1.26.7七后端构建及前端类型检查通过，正式YAML启动新IM RPC（8082 PID14180）和IM API（8891 PID22208），API到RPC的TCP连接已建立。会话接口直连及经Vite代理无JWT均401，前端localhost:3000为200。此前“未构建/重启”仅为历史状态；真实JWT/消息查询与分页仍未验证。日志在临时baiyun-runtime-20261019-052546，源业务/配置未代改。

当前审阅结果：用户已实现API ListConversationsLogic，JWT身份→ImRpc调用→嵌套响应及分页映射静态核对通过；“新logic占位”仅描述此前状态。代理未构建/重启/调用接口，当前进入用户验证阶段。完成最新RPC/API构建并重启两服务、确保用户RPC可用后，再携带JWT测试GET /api/im/conversations?limit=1及beforeId下一页；无令牌、非法游标/数量、空列表和不同账号会话隔离也待验证。前端尚未切换到该接口。

后续最新：用户已补齐im.api并生成类型/logic/路由，GET /api/im/conversations已列在rest.WithJwt组，原历史入口保留。新API logic仍为占位，当前指导从ctxdata读身份、调用ImRpc.ListConversations并映射响应；“尚未生成”仅描述此前指导时状态。未代构建/重启或执行HTTP/JWT测试。完整实现后需重启IM RPC（加载用户RPC客户端及新查询）和IM API，再验证HTTP；仅生成路由不等于功能可用。

现有API源码已有Auth/ImRpc配置结构、IM客户端初始化和历史查询logic；以下旧日期的“尚未接入”表述属于历史状态。本轮未构建、启动或接口测试。

计划复用当前8891服务及ImRpc连接增加JWT GET /api/im/conversations，查询参数beforeId/limit，当前用户ID从JWT取得，不接受客户端指定userId；返回会话列表、最新消息及nextCursor/hasMore。当前im.api/types/routes还没有该接口，用户先编写协议并用goctl api go生成，后续再填logic；不把规划路径当成可调用接口。

昵称由IM RPC调用用户RPC.GetUsers补充，API仍只依赖IM RPC；实际调用链需Mongo/etcd和用户RPC、IM RPC可用，再运行IM API。无新增端口、容器、中间件或配置字段，现有HTTP生产转发方案沿用。代理仅同步指导，未改业务、YAML、部署文件或运行服务。

2026-10-14：API骨架已生成，8891已配置；Auth运行配置、ImRpc客户端及logic尚未接入。未构建/启动/服务器部署。不能将空logic视为历史查询完成。

## 用途与环境

apps/im/api提供GET /api/im/messages/:friendUserId，携带beforeId/limit查询参数，JWT鉴权后调用IM RPC读取Mongo消息。依赖用户登录令牌、云etcd及IM RPC8082，Mongo由RPC访问，API不直连Mongo。项目go-zero1.10.3/goctl1.10.2、本机PowerShell/Go1.26.7；尚无对应Dockerfile或Compose服务。

## 配置与启动

apps/im/api/etc/im.yaml的Name可用im-api、Host0.0.0.0、Port8891。Auth.AccessSecret必须与用户API签发令牌的密钥一致，AccessExpire沿用用户API配置。ImRpc使用zrpc.RpcClientConf，Etcd.Hosts沿用云etcd实际地址、Key im.rpc。正式配置保持忽略、im.example.yaml仅放占位值。API无数据库持久化卷。

完成客户端与logic接入后，本机根目录执行（当前待执行）：

```powershell
go build ./apps/im/api/...
$env:NO_PROXY = "*"
go run ./apps/im/api -f ./apps/im/api/etc/im.yaml
```

启动顺序Mongo/etcd→IM RPC→IM API→前端。服务器独立容器网络中的localhost代表容器自己，RPC注册地址必须可达，后续再准备服务器网络/镜像，不套用未存在的容器命令。

## 验证、操作与排错

后续从用户登录取得JWT，查询自己与聊天对象的历史，验证无令牌401、非法游标、上滚分页与空会话；不输出令牌。现阶段未执行。终端Ctrl+C停止，修改Go代码需重启；查看本机启动stdout/stderr，401核对密钥/有效期，RPC不可用核对im.rpc Key/8082注册，端口冲突核对8891监听进程。

前端开发代理/api/im尚未添加，生产站点Nginx转发也未部署；直接浏览器使用接口前需完成代理与logic。数据由Mongo持久化，发布前保留前版代码/配置及Mongo备份，回退API不删除数据库。

依赖文档：[IM RPC](im-rpc.md)、[MongoDB](mongodb.md)、[etcd](etcd.md)、[Web](web.md)。

2026-10-14用户授权重启前后端：初查八端口均无旧监听进程；七后端Go build通过。隐藏启动user/social/im RPC（8080 PID31524、8081 PID1840、8082 PID21720）、user/social/im API（8888 PID3044、8889 PID27248、8891 PID8568）、WS（8890 PID26788）和Vite3000 PID4980。NO_PROXY=*仅Go子进程继承，未改持久环境。日志及清单C:/Users/29417/AppData/Local/Temp/baiyun-runtime-20261014-104822，指针TEMP/baiyun-runtime-current.txt。

WS首次启动失败：正式im.yaml中SocialRpc Etcd Hosts末尾多引号，导致发现地址含引号并超时。依据原配置只修一处引号写最新临时im-runtime.yaml并隐藏启动，保留最新Mongo配置；正式源YAML未改，需用户修该行后再切回。以实际-f临时路径识别WS。修正后stderr空，八端口均监听。社交RPC初期有单条bad resolver state日志，后续8081持续监听；未以此推断真实业务成功。

启动健康核对：前端HTTP200，IM API直接及Vite代理历史路由无JWT均401，说明代理/鉴权入口可达。未登录、未读写业务数据库、未运行Playwright或聊天历史功能测试。下一步用户刷新localhost:3000并打开好友聊天，验证历史/上滚；RPC/WS代码持久化与分页真实结果待用户确认。


## 2026-10-20群历史HTTP
新增JWT GET /api/im/groups/:groupId/messages，复用8891和ImRpc；操作者从JWT取。新群handler将RPC权限/不存在等错误转HTTP403/404 JSON。构建通过，尚未用真实群验证或发布；沿用/api/im代理，无新增端口。[群聊运行](../development/groups/05-web-and-verification.md)。
