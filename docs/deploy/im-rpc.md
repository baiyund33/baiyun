# IM 历史查询 RPC 运行

2026-10-20部署补充：新增apps/im/rpc/Dockerfile及根Compose的im-rpc，依赖user-rpc/social-rpc，内部8082不发布，etc/im.yaml只读挂载。正式配置未修改，容器服务名和发现地址须按[七后端Compose](backend-compose.md)填写。Docker/服务器实测待执行，下方旧进度按日期阅读。

当前状态（2026-10-20）：基础群聊和单聊已读代码已接入并完成本地构建/模拟检查；群MySQL建表、相关后端重启及真实账号验收待执行。最新入口见[群聊运行文档](../development/groups/05-web-and-verification.md)，下方较早日期记录保留为历史。


## 2026-10-19 会话列表依赖接入指导

最新核对：用户已补齐Config.UserRpc、正式YAML的UserRpc块、svc userclient.User与NewUser(MustNewClient)构造，配置块在内存中与社交RPC比较一致，未输出内容；以下“尚未接入”描述为此前指导状态。代理尚未构建/重启或实际调用用户RPC，连接待验证；ListConversationsLogic仍为空，当前进入业务逻辑编写。

源码核对：IM RPC已有Mongo与ChatLogModel，历史查询logic存在，新增会话RPC骨架及Model聚合也已存在；ListConversationsLogic仍为空。本轮未重新构建、启动或执行真实查询，以下旧日期记录属于历史状态。

会话列表需要用户昵称，计划通过已有用户RPC.GetUsers批量获取。用户需在`apps/im/rpc/internal/config/config.go`增加UserRpc RpcClientConf、正式`etc/im.yaml`复制现有社交RPC顶层UserRpc块、`internal/svc/servicecontext.go`创建userclient.User。当前IM三处尚未接入，不能标为完成。

配置复用`apps/social/rpc/etc/social.yaml`中的UserRpc块及其服务发现/必要认证，仅复制该块；IM服务自己的Etcd是向etcd登记自身，UserRpc.Etcd是查找用户服务，二者用途不同。沿用现有用户RPC服务发现，不新增etcd或用户服务实例；正式凭据不进入文档和示例。

后续查询前置顺序为已有Mongo/etcd和用户RPC可用→配置完整的IM RPC→IM API→前端。未来容器环境中，用户RPC注册地址仍需对IM RPC可达；不能把其他容器地址直接写成localhost。调用失败需检查用户服务、发现和网络，Model能读取消息不代表用户昵称RPC成功。

本轮仅同步接入指导，未改正式配置、示例、Dockerfile或Compose；完成三处修改后再构建及运行验证。原消息数据不迁移，不新建会话集合。

2026-10-14：骨架已生成；Mongo配置和Model接入仍待用户修改，ListChatHistory为空实现。未构建/启动/服务器部署，不把骨架视为查询完成。

## 用途与前置

apps/im/rpc为后续HTTP历史查询提供ListChatHistory，复用apps/im/models/chat_log数据，与WS使用相同Mongo业务库及集合。依赖已部署MongoDB和云etcd，版本以项目go-zero v1.10.3、goctl v1.10.2为准；本机Go1.26.7/PowerShell。RPC尚无Dockerfile或服务器Compose服务，不提供不存在的容器命令。

## 文件与配置

apps/im/rpc/etc/im.yaml：Name im.rpc，ListenOn计划0.0.0.0:8082，Etcd.Hosts沿用已有云服务器的真实可达地址，Key im.rpc。生成默认8080与用户RPC冲突、本机etcd地址与当前部署不符，需用户修改后才启动。

Mongo.Url复制WS实际URI，Mongo.Db必须同WS（不能只复制用户名而指向另一库），集合chat_log由ServiceContext初始化。正式YAML不提交凭据；im.example.yaml同步占位配置。配置仍仅计划，后续核对实际字段。

本机Go访问Mongo服务器映射端口、etcd服务器地址；将来容器内localhost指本容器，应改可达组件地址并保证注册RPC地址可被API访问。认证和持久化见[MongoDB](mongodb.md)、发现见[etcd](etcd.md)。

## 本机操作（待配置及逻辑完成后）

```powershell
cd E:\code\baiyun
go build ./apps/im/rpc/...
$env:NO_PROXY = "*"
go run ./apps/im/rpc -f ./apps/im/rpc/etc/im.yaml
```

启动顺序：Mongo/etcd可用→IM RPC→未来IM API→前端历史查询。若运行配置没有Mongo字段，先补字段；示例不得直接当实际凭据启动。

## 验证与排错

配置接入后核对8082监听、etcd Key及日志；查询逻辑实现后再测试真实ListChatHistory正常/非法ID/游标/分页边界。空骨架响应不代表数据查询成功，端口监听也不能代替Mongo读取验证。本轮均未执行。

终端Ctrl+C停止；修改Go代码需重新go run。8082冲突检查监听进程，发现超时检查云etcd注册地址，Mongo认证失败核对authSource及业务库访问权限；日志不可输出密码或完整认证URI。

## 数据与变更

RPC读取已有chat_log，不独立保存文件；Mongo实际持久化目录见组件文档。本步骤不删集合、卷或数据库。部署变更前保留上一版代码/配置和Mongo备份，服务器发布及回退仍待后续制定。

2026-10-14用户授权重启前后端：初查八端口均无旧监听进程；七后端Go build通过。隐藏启动user/social/im RPC（8080 PID31524、8081 PID1840、8082 PID21720）、user/social/im API（8888 PID3044、8889 PID27248、8891 PID8568）、WS（8890 PID26788）和Vite3000 PID4980。NO_PROXY=*仅Go子进程继承，未改持久环境。日志及清单C:/Users/29417/AppData/Local/Temp/baiyun-runtime-20261014-104822，指针TEMP/baiyun-runtime-current.txt。

WS首次启动失败：正式im.yaml中SocialRpc Etcd Hosts末尾多引号，导致发现地址含引号并超时。依据原配置只修一处引号写最新临时im-runtime.yaml并隐藏启动，保留最新Mongo配置；正式源YAML未改，需用户修该行后再切回。以实际-f临时路径识别WS。修正后stderr空，八端口均监听。社交RPC初期有单条bad resolver state日志，后续8081持续监听；未以此推断真实业务成功。

启动健康核对：前端HTTP200，IM API直接及Vite代理历史路由无JWT均401，说明代理/鉴权入口可达。未登录、未读写业务数据库、未运行Playwright或聊天历史功能测试。下一步用户刷新localhost:3000并打开好友聊天，验证历史/上滚；RPC/WS代码持久化与分页真实结果待用户确认。


## 2026-10-20群历史接入（最新状态）
新增ListGroupHistory与SocialRpc配置/客户端，先经社交RPC检查当前群成员，再读group_<ID>历史。正式im.yaml已从本项目WS复制SocialRpc块，示例im.example.yaml已补齐；未输出凭据。依赖顺序增加社交RPC可用→IM RPC，端口8082不变。本轮构建/模拟权限与分页测试通过，但尚未重启/服务器发布；旧日期未实现描述属于历史。运行及回退边界见[群聊文档](../development/groups/05-web-and-verification.md)。
