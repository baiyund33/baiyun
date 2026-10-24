# 服务端单聊会话列表

更新：2026-10-19。用户已实现RPC/HTTP会话查询链，七后端已构建启动；前端已接入服务端分页，类型、生产构建及17项模拟测试通过。真实账号查询、页面滚动和聚合性能仍待验证，详见[前端文件及验收步骤](web-conversations.md)。

最新运行验证：用户授权重启后，七后端Go1.26.7构建及前端类型检查通过，新进程已启动，IM RPC8082/IM API8891及其用户RPC依赖的TCP连接建立。新GET /api/im/conversations?limit=1直连和经Vite代理无JWT均返回401，证明新路由已加载并启用鉴权；未执行真实JWT查询或数据库聚合，不代表业务分页已通过。前端localhost:3000返回200；本轮已替换旧恢复方案，改用服务端会话分页。运行记录见当日任务R-20261019-05。

## 目标和范围

旧前端曾通过账号缓存及逐个好友查询最新历史恢复最近会话，现已替换为IM服务的专门分页查询，一页返回聊天对象、昵称和最新一条消息。已有消息属于会话，好友关系是否仍存在不作为历史会话查询条件；当前用户只能查询自己参与的会话。

第一版只支持有消息的单聊会话。空会话、置顶、隐藏、持久化未读、群聊和多实例消息转发不在本次范围。浏览器手动打开的空会话可在当前页面显示并缓存；刷新同步首页后，未出现在服务端且本次尚未打开的空会话会隐藏。

## 参考与差异

参考根目录为`E:/code/go-zero-im/easy-im-master/go-im`，本次只读核对以下相对路径：

- `apps/im/rpc/im.proto`、`apps/im/api/im.api`：会话协议和HTTP入口。
- `apps/im/rpc/internal/logic/getconversationslogic.go`：查询用户会话并补充摘要/未读。
- `apps/im/api/internal/logic/getconversationslogic.go`：从JWT取得当前身份后调用RPC。
- `apps/im/model/conversationtypes.go`、`conversationstypes.go`、`conversationmodel.go`：独立会话摘要及用户会话状态。
- `apps/im/rpc/internal/config/config.go`、`internal/svc/servicecontext.go`、`im.go`：配置结构、Model初始化及RPC注册。

参考项目维护独立会话集合及已读量。本项目先复用已有`chat_log`，查询时按会话分组取最新消息，减少新增写入链和旧数据回填；后续数据量增大或需要更多会话状态时，再评估独立摘要集合。仍沿用go-zero的proto→goctl→logic/svc/models→API流程，不照搬参考配置中心或消息队列。

## 第一小步：编写协议

目标文件：[apps/im/rpc/im.proto](../../apps/im/rpc/im.proto)。保留已有`ChatMessage`、历史查询请求/响应以及原RPC，在`service Im`前追加：

```proto
// 会话列表中的一项，不是新增一条聊天消息。
message Conversation {
  string conversation_id = 1; // 双方共同的会话ID，例如17_18。
  int64 peer_user_id = 2;     // 对当前用户而言，聊天另一方的用户ID。
  string name = 3;            // 聊天另一方的昵称。
  ChatMessage last_message = 4; // 该会话最新一条消息，复用已有定义。
}

message ListConversationsRequest {
  int64 user_id = 1;  // 当前用户，由HTTP API从JWT取得后传入RPC。
  string before_id = 2; // 上一页最后一个会话的last_message.id，首屏传空。
  int32 limit = 3;    // 每页数量，计划默认20、最大50，需logic实际校验。
}

message ListConversationsResponse {
  repeated Conversation list = 1; // 本页会话，按最新消息ID从新到旧排列。
  string next_cursor = 2; // 下一页游标，无更多时返回空字符串。
  bool has_more = 3;      // 是否还能继续加载更早活跃的会话。
}
```

在原有`service Im`内部追加一行，不另建第二个同名service：

```proto
rpc ListConversations(ListConversationsRequest) returns (ListConversationsResponse);
```

以上协议已由用户写入实际文件。不能把协议中limit的注释当成已实现的校验。

### 下一步：用户执行生成

本机`C:/Users/29417/go/bin/goctl.exe --version`实测为1.10.2，`rpc protoc --help`确认支持`--zrpc_out`和`--name-from-filename`。代理工具终端的PATH不含goctl，通过绝对路径核对版本和帮助，未改变环境。用户在项目根目录PowerShell执行：

```powershell
goctl rpc protoc apps/im/rpc/im.proto --go_out=apps/im/rpc --go-grpc_out=apps/im/rpc --zrpc_out=apps/im/rpc --name-from-filename
```

若用户终端也找不到goctl，可将命令开头的`goctl`替换成`& "C:/Users/29417/go/bin/goctl.exe"`；protoc及Go插件也需能在实际执行终端找到。代理未执行该生成命令。

已核对用户生成的`im/im.pb.go`、`im/im_grpc.pb.go`、`imclient/im.go`、`internal/server/imserver.go`及`internal/logic/listconversationslogic.go`：均有新增类型/方法，目录正确，原历史logic保留。代理未代执行生成或构建。骨架只完成协议衔接，Mongo查询和分页仍未实现。

## 第二小步：Model查询（用户已实现，运行待验证）

仅修改`apps/im/models/chatlogmodel.go`：在ChatLogModel接口中追加`ListRecentConversations(ctx context.Context, userID int64, beforeID string, limit int64) ([]*ChatLog, error)`，并由customChatLogModel实现；保留ListByConversation，不改chatlogmodelgen.go。

方法返回每个会话的最新一条ChatLog，RPC logic后续将它组装为Conversation。Model不调用用户RPC，也不返回协议结构体。昵称由RPC业务层批量补充。

聚合顺序：

| 阶段 | 意图 |
| --- | --- |
| $match，$or | 只取fromUserId或toUserId为当前用户的消息，限定本人数据 |
| $sort，_id:-1 | 先按消息ID从新到旧排序 |
| $group，_id:$conversationId | 同一会话分为一组 |
| latest:$first:$$ROOT | 每组保存排序后的第一条完整消息，latest是临时结果字段 |
| $replaceRoot，newRoot:$latest | 将完整消息放回顶层，恢复ChatLog结构及原消息_id |
| 可选$match，_id:$lt:游标 | 对会话最新消息应用下一页条件，必须在分组之后 |
| $sort，_id:-1 | 分组不保证输出顺序，需要重新排序 |
| $limit | 限制返回会话条数，RPC最多请求50+1条 |

指导代码采用`[]bson.M`保存有顺序的多个阶段，每个阶段只有一个操作键；内部筛选文档沿用已有bson.M。新增errors导入：userID<=0或limit不在1..51时返回普通Model错误；非空beforeID需用ObjectIDFromHex转换，失败返回现有ErrInvalidObjectId。RPC后续仍负责参数校验与gRPC业务错误转换，不依赖Model替它映射错误码。

执行方式为`list := make([]*ChatLog, 0)`后调用`m.conn.Aggregate(ctx, &list, pipeline)`；错误原样返回，无会话返回空切片而非ErrNotFound。实际mon.Model.Aggregate内部关闭游标并解码，不能套用原生Collection.Aggregate的cursor返回值写法。

两个排序的作用不同：第一个保证每组$first选中最新消息，第二个保证会话列表从最近到更早排列。先按游标筛旧消息再分组，会使上一页会话的旧消息重新出现在后续页，因此不能把分页过滤塞进第一个$match。

已核对[MongoDB聚合说明](https://www.mongodb.com/docs/drivers/go/current/aggregation/)及[$group文档](https://www.mongodb.com/docs/manual/reference/operator/aggregation/group/)；本机驱动源码也确认聚合接受文档切片。当前尚未新增查询索引或验证聚合性能；查询一次不代表扫描数据量很少，索引和执行计划在Model完成后的验证中继续检查，不承诺生产大数据量性能。

## 第三小步：IM RPC接入用户RPC（已静态核对，连接待验证）

消息Model只保存用户ID，昵称来自用户服务。查询会话时计划先读取本页会话、收集对方ID，再复用已有UserRpc.GetUsers一次批量取昵称；因此先初始化用户RPC客户端。

已读取本项目`apps/social/rpc/internal/config/config.go`、`internal/svc/servicecontext.go`以及用户`userclient/user.go`：社交RPC已有同样的UserRpc配置与构造，用户客户端已提供GetUsers。用户已为IM RPC完成下面三处修改；配置块去除空白及整行注释后与社交配置一致，仅输出比较结果，没有输出地址或凭据。

用户依次修改：

1. `apps/im/rpc/internal/config/config.go`：在Config增加`UserRpc zrpc.RpcClientConf`；已有zrpc导入可复用，Mongo字段保留。
2. `apps/im/rpc/etc/im.yaml`：将当前可用的`apps/social/rpc/etc/social.yaml`中完整顶层UserRpc配置块复制到IM RPC配置，保留发现方式和必要认证；保留IM服务自己的Etcd、ListenOn、Mongo等配置，不把整个社交配置替换进去。示例文件若维护，使用占位值，不写真实凭据。
3. `apps/im/rpc/internal/svc/servicecontext.go`：追加userclient和zrpc导入、`UserRpc userclient.User`字段及`UserRpc: userclient.NewUser(zrpc.MustNewClient(c.UserRpc))`构造项，保留原ChatLogModel。

Config是配置结构，YAML提供连接用户服务的实际信息，ServiceContext创建可调用的客户端；新增字段不等于已调用GetUsers。完成后logic才能通过`l.svcCtx.UserRpc.GetUsers`补昵称。IM服务继续只访问自己的消息Model，不跨服务直接查询用户MySQL表。

部署依赖说明同步到`docs/deploy/im-rpc.md`：实际会话查询将依赖用户RPC及其既有服务发现。代理未修改这些业务/配置文件、未构建/启动，也没有新增中间件。三处接入目前静态通过，实际连接待验证。

## 第四小步：RPC logic（用户已实现，运行待验证）

目标文件为`apps/im/rpc/internal/logic/listconversationslogic.go`。保留生成的结构体和构造函数，增加fmt、userclient、v2 bson、gRPC codes/status导入，并替换占位ListConversations方法、追加接收者为ListConversationsLogic的getConversationNames辅助方法。

处理流程：

1. 读取user_id/before_id/limit；当前用户必须大于0，limit=0默认20，其他值必须1..50；非空游标必须能转换为ObjectID。不信任协议注释代替实际检查。
2. 调用ChatLogModel.ListRecentConversations(l.ctx, userID, beforeID, limit+1)；数据库错误映射Internal，不向外暴露原始数据库错误。
3. len(records)>limit表示有下一页；先裁剪到limit，再收集用户ID，避免为多查那条获取昵称。
4. 每条记录是一个会话的最新消息。检查记录非nil、消息ID和会话ID存在、双方包含当前用户，再从另一方得到peer_user_id（正数且不同于自己），组装Conversation和LastMessage。数据结构异常返回Internal。
5. getConversationNames收集本页peer IDs并调用已有UserRpc.GetUsers；每页至多50个，在用户RPC100个上限内。空ID列表直接返回空map，不调用用户RPC；调用错误原样返回以保留错误码。
6. 通过map按用户ID匹配昵称，不能依赖GetUsers返回顺序。缺失或空昵称时回退为“用户 <ID>”，保留会话及分页结果。
7. has_more为true时，next_cursor为裁剪后最后一条记录的ID.Hex；否则为空。list使用非nil空切片初始化，没有消息是正常空结果。

例如每页20条先查询21条；存在21条时只返回前20条，第20条的ID作为下一页游标，第21条留给下次查询。使用第21条作游标会跳过它，使用第一条作游标会重复返回数据。

同一条记录发送人为当前用户时peer为接收人，否则peer为发送人。例如from=18/to=17，用户17查询时peer=18，用户18查询时peer=17；LastMessage的from/to保持原消息方向，不随查看者交换。

已核对用户填写的ListConversationsLogic及helper与上述流程一致，未发现明显静态问题。代理未执行格式化、构建或业务查询；用户验证命令为项目根目录`gofmt -w apps/im/rpc/internal/logic/listconversationslogic.go`、`go build ./apps/im/rpc/...`。构建只检查编译，不表示Mongo聚合/昵称RPC/分页实测通过；HTTP入口仍待接入。

## 第五小步：HTTP协议与生成（用户已完成，静态核对）

当前`apps/im/api/im.api`仅有历史路由，API config已具备Auth/ImRpc、svc已初始化imclient.Im，现有历史logic已使用ctxdata.GetUserID取JWT身份；本轮无需再初始化用户RPC到API，昵称由IM RPC处理。

用户在现有type组内追加：

```go
ListConversationsReq {
    BeforeId string `form:"beforeId,optional"`
    Limit int32 `form:"limit,default=20"`
}
Conversation {
    ConversationId string `json:"conversationId"`
    PeerUserId int64 `json:"peerUserId"`
    Name string `json:"name"`
    LastMessage ChatMessage `json:"lastMessage"`
}
ListConversationsResp {
    List []Conversation `json:"list"`
    NextCursor string `json:"nextCursor"`
    HasMore bool `json:"hasMore"`
}
```

LastMessage复用已有API ChatMessage定义。HTTP请求仅包含beforeId/limit，没有userId；未来logic从JWT读取当前用户后传入RPC。

在现有jwt:Auth对应的service im中追加：

```go
@handler listConversations
get /api/im/conversations (ListConversationsReq) returns (ListConversationsResp)
```

保留原历史路由。API协议保存后，用户在项目根目录执行：

```powershell
goctl api go --api apps/im/api/im.api --dir apps/im/api
```

已绝对路径调用本机goctl.exe --version及api go --help，确认1.10.2支持--api/--dir，默认style为gozero；代理未执行生成。若终端找不到goctl，沿用前文的绝对路径调用方式。

已核对用户生成的internal/logic/listconversationslogic.go、types/types.go和handler/routes.go：新类型与路由存在，会话与历史GET路由共用rest.WithJwt，原历史logic保留；新logic仍为todo占位。代理未代生成或测试HTTP，不能根据路由存在宣称会话查询可用。

## 第六小步：API logic（用户已实现，静态核对通过）

只修改`apps/im/api/internal/logic/listconversationslogic.go`，保留构造函数和现有结构体。新增imclient、ctxdata、codes/status导入。参考当前同目录ListChatHistoryLogic的JWT→RPC→types映射方式。

业务顺序：

1. `ctxdata.GetUserID(l.ctx)`取得JWT中的当前用户ID，失败直接返回；HTTP请求不携带自己的用户ID。
2. `l.svcCtx.ImRpc.ListConversations(l.ctx, &imclient.ListConversationsRequest{UserId:userID, BeforeId:req.BeforeId, Limit:req.Limit})`，调用错误原样返回。参数上限/游标校验由RPC负责，API不再重复实现相同业务判断。
3. 初始化非nil空`[]types.Conversation`。遍历RPC列表；若某项或LastMessage为nil，返回Internal而非生成无意义的零值消息。
4. 映射ConversationId、PeerUserId、Name，以及嵌套LastMessage的Id/FromUserId/ToUserId/Content/SentAt，转换成API的值结构体。保留RPC给出的发送方向，API不重新计算peer或再查昵称。
5. 返回List、NextCursor、HasMore；后两项原样透传RPC，不在API重新分页。

RPC的LastMessage是`*im.ChatMessage`，API生成的LastMessage是`types.ChatMessage`值，两种类型属于不同包且结构独立，不能直接赋值；逐字段转换是协议衔接，业务规则仍在RPC。

用户修改后可在项目根目录执行`gofmt -w apps/im/api/internal/logic/listconversationslogic.go`及`go build ./apps/im/rpc/... ./apps/im/api/...`。代理未代执行。后续重启最新IM RPC与IM API、确保用户RPC可用，再用GET `http://localhost:8891/api/im/conversations?limit=20`及Bearer JWT验证；逻辑已填写仍不代表HTTP调用已经成功。无令牌应拒绝，空列表应返回list:[]，有下一页时用nextCursor作为beforeId继续请求。

### 本轮审阅结果

用户已填写上述logic，实际代码通过静态审阅：

- handler解析请求后将r.Context传入构造函数；路由共用rest.WithJwt，GetUserID读取已验证身份。
- RPC请求仅由API补入UserId，BeforeId/Limit正确透传；客户端接口和服务端方法均存在。
- record及LastMessage先判nil，再逐字段转换到API值结构体，发送/接收方向保留。
- 使用make初始化列表，空结果保持JSON数组；NextCursor/HasMore原样透传，不在API重复分页。
- 下游错误原样返回；当前IM API没有自定义httpx错误处理，失败响应沿用框架默认，不能假定所有失败正文都是JSON。

本轮只读审阅及文档维护，未改业务/配置、未执行构建、启动或真实账号/接口/数据库测试。现有RPC/Model/handler/types调用链未发现明显静态问题，不等于运行验收完成。

下一项用户验证：构建最新RPC/API后重启两者，确保用户RPC可用；携带JWT请求limit=1便于核对多会话分页，hasMore=true时使用nextCursor作为beforeId取下一页。检查本人会话、双方方向/peer/昵称、无令牌拒绝、非法游标/limit拒绝、无消息账号list:[]。只有一个会话时hasMore=false是正常结果，不可据此声称完整多页场景已验证。前端已替换逐好友历史扫描，真实HTTP验收仍待用户确认。

### 2026-10-19 运行前只读核对

用户继续要求下一步，代理只读检查端口与进程：用户RPC8080 PID28580，IM RPC8082 PID19332、IM API8891 PID29144。IM进程均来自临时运行目录baiyun-runtime-20261019-021523/bin，启动于02:18；会话RPC logic修改于05:04、API logic修改于05:19。因此当前监听的是修改前的旧二进制，端口正常不代表新接口已加载。

未停止、构建、重启或发起业务请求。用户需先构建，再停止已核对的旧IM RPC/API，分别在两个项目根目录PowerShell终端使用NO_PROXY=*及go run启动当前源码与正式YAML；用户RPC目前已有监听。具体停止操作应同时核对进程路径，避免使用旧记录PID误停其他程序。进程ID和上述时间只是本次快照，不作为长期固定启动配置。

## 学习要点

用户17与18互发十条消息：ChatMessage有十条，但会话列表只显示双方聊天的一项Conversation，last_message是这十条中最新的一条。用户17查看时peer_user_id是18，用户18查看同一会话时peer_user_id是17；conversation_id都为17_18。

repeated Conversation是有顺序的多项列表，适用于按最近消息排序与分页；不采用参考的map响应。last_message复用ChatMessage，避免重新定义一组含义相同的消息字段。

这里的before_id指消息ID，不是17_18这样的会话ID，也不是上一页第一项的ID。后续按最新消息ObjectID倒序查询，RPC多查一条判断has_more，返回裁剪后最后一项的最新消息ID。ObjectID排序是当前分页约定，不代表跨机器的严格消息发生顺序。

API未来从JWT读取当前用户，HTTP参数不允许客户端指定user_id；RPC需要显式接收它，因为RPC处理逻辑不会自动获得浏览器HTTP请求的JWT上下文。

## 分阶段实现回顾（下列静态核对之后，已完成构建和前端接入）

1. 用户已生成RPC骨架，代理静态核对通过，未执行构建验证。
2. 用户已在[chatlogmodel.go](../../apps/im/models/chatlogmodel.go)实现自定义聚合，静态核对通过；真实查询及性能待验证。
3. RPC logic已由用户实现，参数/分页/peer/批量昵称/缺失用户回退静态通过，运行待验证。
4. IM RPC的config/YAML/svc用户RPC客户端已由用户接入并静态核对，真实连接待验证。
5. 当前用户在[im.api](../../apps/im/api/im.api)新增JWT路由`GET /api/im/conversations`并生成，后续logic从JWT取得当前用户后调用RPC。
6. 前端改为请求会话列表并滚动分页；缓存继续用于首屏展示，不再逐好友查询历史。

当前调用链：前端→JWT HTTP入口→API ListConversationsLogic→IM RPC ListConversationsLogic→ChatLogModel聚合；用户RPC批量补昵称后返回。

聚合必须先限定当前用户参与的消息，再为每个会话选最新一条，然后对会话摘要应用分页游标。不能先截取旧消息再分组，否则一个已有新消息的会话会因旧消息重新出现在后续页。后续Model步骤再结合实际代码解释各聚合阶段和索引；活跃会话在分页期间移动时仍需前端按会话ID去重，必要时刷新首屏，不承诺快照分页。

## 验证与状态

### 前端接入前的控制台接口验证（历史指导，脚本仍可辅助验收）

以下脚本提供于前端接入前，当时页面尚未调用会话接口；目前页面已通过listConversationsApi接入，可以直接使用左侧会话列表验收。该脚本仍可用于limit=1的只读分页核对。

用户可先登录http://localhost:3000/，在浏览器F12控制台执行下面的开发环境脚本。它从Vite提供的现有auth模块导入request，复用登录令牌及/api/im同源代理，不打印令牌；只读查询第一页，若有更多再查询第二页。

```javascript
(async () => {
  try {
    const { request } = await import('/src/api/auth.ts');
    const first = await request('/conversations?limit=1', { method: 'GET' }, true, '/api/im');
    console.log('第一页', first);
    if (first.hasMore) {
      const query = new URLSearchParams({ limit: '1', beforeId: first.nextCursor });
      const second = await request(`/conversations?${query}`, { method: 'GET' }, true, '/api/im');
      console.log('第二页', second);
    }
  } catch (error) {
    console.error('会话接口测试失败', error);
  }
})();
```

Network过滤conversations，确认请求路径、200响应、list/nextCursor/hasMore；至少两个历史会话才能完整核对limit=1分页，第二页不能重复第一页会话。每条lastMessage应为对应会话最新消息，peerUserId为另一方，双方包含当前账号。空历史账号list=[]正常；401需重新登录，RPC错误需按实际返回排查。

该导入路径仅适用于当前Vite开发服务，不是生产部署用法；脚本是浏览器中调用后端接口，没有把结果绑定到左侧列表，也不代表前端功能已接入。目前P7-03-09的代码已接入，页面点击/滚动可按前端文档验收。该段脚本指导当时没有执行账号操作；前端实现轮也未登录或查询真实数据。

本轮仅静态阅读现有代码和本机依赖源码。go-zero v1.10.3的mon.Model.Aggregate支持结果解码并在框架内关闭数据库游标，mongo-driver/v2为v2.8.0。未执行代码生成、Go构建、数据库查询或接口测试，未修改业务文件或运行配置。

后续验收包括：仅返回本人会话、双方peer正确、最新消息正确、同秒消息可区分、多页不重复行、无消息返回空列表、删除好友后历史会话仍可查询、用户资料缺失时保留摘要。真实分页和离线回看的旧待办仍保留。

部署依赖沿用[MongoDB](../deploy/mongodb.md)、[IM RPC](../deploy/im-rpc.md)、[IM API](../deploy/im-api.md)及已有用户RPC/etcd；本轮无组件或部署配置变化。聚合性能及索引需要在后续Model开发时确认，不能用规划代替实测。

## P7-03-09 前端已接入（2026-10-19）

新增Conversation/ListConversationsResponse、listConversationsApi及conversationPager；useRecentConversations改为单页游标读取，移除逐好友历史扫描。ConversationList滚动加载下一页，错误保留游标并重试；Workspace点击“消息”刷新首页，保留实时预览和当前打开会话。已读数仍仅本页面状态。

前端按账号先读缓存，再按服务端已加载会话加本次活动会话展示。HTTP旧结果按ObjectID比较，不能覆盖刚收到的较新WS消息；刷新和退出均取消旧请求，并检查请求身份，防止迟到响应覆盖新状态。分页期间会话可移动，需刷新首页，不承诺快照一致性。

实际验证：TypeScript --noEmit通过；Node17项模拟测试通过；Vite52模块生产构建通过，临时产物baiyun-server-conversations-20261019-093500/final-dist。localhost:3000、更新Hook和Pager模块HTTP200；八服务原PID继续监听，未改后端/运行配置，未重启服务、使用Playwright或查询真实账号数据。

前端逐文件职责、运行命令、学习要点与人工测试清单见[会话侧栏](web-conversations.md)。P7-03-08真实JWT业务查询和P7-03-09人工界面验收仍待用户，不因模拟测试通过而标记P7阶段完成。