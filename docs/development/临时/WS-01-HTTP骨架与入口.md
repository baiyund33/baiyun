# WS阶段01：先建立普通HTTP骨架

上一阶段：[学习路线](WS-00-学习路线与阅读方法.md)。这一阶段只理解服务启动与请求入口，不急着操作WebSocket。

## 1. 本阶段目标

先让你能解释：浏览器请求GET /ws时，go-zero怎样找到对应函数。

本阶段结束时，入口可以存在，但**还没有WebSocket升级和消息循环**。返回HTTP200不等于聊天连接建立。

## 2. 开始时创建哪些文件

开发位置是`apps/im/ws`。正式项目沿用go-zero的.api→goctl流程，不另建一个原生HTTP练习服务。

```go
syntax = "v1"

info (
    title: "即时聊天服务"
    desc: "提供 WebSocket 连接入口"
)

service im {
    @handler wsConnect
    get /ws
}
```

这是[当前im.api](../../../apps/im/ws/im.api)的定义。它声明路径，不能直接理解为“WebSocket已经实现”。

当初生成骨架的方式，在项目根目录执行：

```powershell
goctl api go --api apps/im/ws/im.api --dir apps/im/ws
```

这是开发步骤回顾。当前已经有业务，不要为了学习再次生成覆盖。

## 3. 生成的每个目录先做什么

| 文件或目录 | 初始职责 | 会不会自动写聊天业务 |
| --- | --- | --- |
| im.go | main入口、读配置、启动服务 | 不会 |
| etc/im.yaml | 运行地址等配置 | 不会 |
| internal/config/config.go | 配置字段结构 | 不会 |
| internal/svc/servicecontext.go | 初始共享工具箱 | 不会 |
| internal/handler/routes.go | 将路径绑定到handler | 不会 |
| internal/handler/wsconnecthandler.go | 接收HTTP请求，调用logic | 不会 |
| internal/logic/wsconnectlogic.go | 生成的占位业务方法 | 不会 |

你可以先把handler理解为入口接待，logic为业务处理，svc为工具箱，config为配置格式。

## 4. 服务启动从im.go开始

[打开当前入口](../../../apps/im/ws/im.go)。核心顺序是：

```go
var c config.Config
conf.MustLoad(*configFile, &c)

server := rest.MustNewServer(c.RestConf)
defer server.Stop()

ctx := svc.NewServiceContext(c)
handler.RegisterHandlers(server, ctx)
server.Start()
```

### conf.MustLoad为什么要&c

它要把配置值写进c，所以接收结构体地址。如果只是传一份值，函数无法直接把当前变量填好。

### server和ctx有什么不同

- server负责HTTP监听、路由执行。
- 这里的ctx是ServiceContext，负责共享依赖。
- 它不等于后面r.Context()返回的请求上下文。

变量名称一样，不代表类型和用途一样。阅读时优先看类型。

## 5. 初始config和svc的教学版本

以下是初始阶段的教学还原，不是让你删掉当前Mongo和RPC字段。

```go
type Config struct {
    rest.RestConf
}

type ServiceContext struct {
    Config config.Config
}
```

这时只需要基本HTTP配置。登录校验、连接管理、好友RPC和Mongo都在后面需要时加入。

配置中的WS端口使用8890，区别于用户API8888和社交API8889。HTTP和WS的程序都可以监听TCP端口；端口数字不是协议类型的定义。

## 6. routes把路径指向handler

[打开routes](../../../apps/im/ws/internal/handler/routes.go)：

```go
Path: "/ws",
Handler: wsConnectHandler(serverCtx),
```

浏览器访问/ws，框架按路径和方法找到这一项。

wsConnectHandler先接收serverCtx，再返回http.HandlerFunc。真正的请求到来时，框架再传w和r。

| 变量 | 解释 |
| --- | --- |
| svcCtx | 本进程已经准备好的共享依赖 |
| w | 向浏览器写HTTP响应的对象 |
| r | 当前HTTP请求，包含路径、请求头等 |

## 7. 初始handler为什么看起来不像聊天

以下为初始阶段教学版本：

```go
return func(w http.ResponseWriter, r *http.Request) {
    l := logic.NewWsConnectLogic(r.Context(), svcCtx)
    err := l.WsConnect()
    if err != nil {
        httpx.ErrorCtx(r.Context(), w, err)
    } else {
        httpx.Ok(w)
    }
}
```

它只调用一个占位方法，然后写普通HTTP响应。请求处理结束，便没有在这里继续等待消息。

当前WsConnectLogic.WsConnect仍是返回nil的占位方法；现在真正的升级与收发在handler中实现，消息业务在同一logic包的SendChatMessage方法中。

## 8. 文件调用关系

```mermaid
flowchart LR
    A[im.go启动] --> B[注册routes]
    C[GET /ws] --> B
    B --> D[wsConnectHandler]
    D --> E[WsConnectLogic.WsConnect]
    E --> F[普通HTTP响应]
```

目录中旧connecthandler.go和connectlogic.go不在当前routes登记链中。当前要读wsconnect，而不是根据两个名字猜哪一个有效。

## 9. 本阶段应该理解哪些知识

你不需要现在就学map、锁或channel。这里只要掌握：

1. .api是接口声明，goctl生成入口代码。
2. main先初始化服务，再注册路由并监听。
3. 一个请求被路由交给handler。
4. handler接收协议，logic处理业务。
5. 初始普通HTTP响应不会自动变成WS。

## 10. 怎么验证你理解了

在脑中走一次GET /ws，指出它经过的三个函数。然后回答：“为什么现在还不能连续收发聊天消息？”
```Text
wsConnectHandler 返回的处理函数
    ↓
NewWsConnectLogic：创建业务逻辑对象
    ↓
WsConnect：执行入口业务逻辑

现在还不能连续收发聊天消息，因为这个阶段尚未执行 Upgrade 将 HTTP 升级为 WebSocket，也没有通过 ReadMessage、WriteMessage 持续读写消息。普通 HTTP 路由存在，不等于 WebSocket 已经建立。
```

答案：没有Upgrade，没有conn，没有ReadMessage/WriteMessage循环。

这里讲的是阶段目标，不代表本次重新执行了早期服务。当前项目已经进入更后面的阶段。

参考项目也有入口、配置和依赖初始化，但它把更多连接细节抽到websocket包。本项目先在go-zero生成的handler里逐步实现，减少初学时的跳转层次。

下一阶段：[先验证登录身份](WS-02-握手身份与来源校验.md)。
