# P8第一部分：单聊持久化已读与未读

更新：2026-10-19。当前状态：Model、RPC和JWT HTTP接口已由用户保存并静态核对；前端可见消息上报及服务端未读同步已接入，类型检查、26项本地模拟测试和前端构建通过。真实双账号/数据库验收待用户，Go后端本轮未构建或重启。原P7真实分页、离线回看与压测待办保留。前端职责及操作见[前端已读功能](web-read-state.md)。

## 目标及当前差距

接入前DesktopWorkspace使用本页面WS消息序号与seen计算未读，刷新后丢失；现在已移除该逻辑。ChatLog已增加ReadAt，IM RPC及HTTP已有MarkMessagesRead，两个查询接口已映射ReadAt/UnreadCount。当前差距是真实视口/异常/多设备验收，以及尚未实现发送方实时已读通知和群聊。

这一小阶段目标：接收方实际展示某批消息后报告这些消息ID，服务端保存readAt；会话列表返回数据库统计的未读数。刷新/重新登录后能够恢复，不因客户端断线清空。后续再做实时已读回执与群聊，不能把“WS写成功”当成已读。

## 参考与差异

已读参考文件（相对E:/code/go-zero-im/easy-im-master/go-im）：

- apps/im/rpc/im.proto：消息readRecords和会话未读字段。
- apps/im/model/chatlogtypes.go、chatlogmodelgen.go：已读记录及更新方法。
- apps/im/model/conversationstypes.go：每个用户的会话数据。
- apps/im/ws/internal/handler/conversation/conversation.go：MarkRead接收具体MsgIds，并使用连接身份。
- apps/im/api/internal/handler/getchatlogreadrecordshandler.go、internal/logic/getchatlogreadrecordslogic.go：HTTP入口和单聊/群聊读取状态的区分。
- apps/im/rpc/im.go、internal/config/config.go、internal/svc/servicecontext.go：路由注册和Model初始化，参考配置只读，不复制其地址、账号或配置中心。

参考已读记录使用字节/位图并经MQ处理，兼顾群聊。本项目先只处理单聊：一条消息只有一个接收方，使用readAt时间戳表达其阅读状态，HTTP API→IM RPC→Mongo直接落库，复用现有配置/Model，不增加Kafka或位图。这种字段只适用于当前单聊；群聊不能用一个readAt表达所有成员阅读，届时单独设计成员阅读状态。

## 业务规则

1. readAt=0或旧文档没有该字段，视为未读；大于0是服务器记录的Unix秒时间戳。旧历史没有阅读证据，初次接入会保守视为未读，不假装还原过去的阅读动作。
2. 发送人不标记自己的消息为接收方已读。只有toUserId等于JWT当前用户的消息可被标记；fromUserId还须等于指定聊天对象。
3. 客户端提交具体message_ids，一批1至100条，去重后处理。不能用“把这个会话全部清零”代替批次确认，不能仅按ObjectID前缀范围将未见消息标已读。
4. 目标消息需存在且全属于指定方向/会话，否则在更新前统一拒绝，不暴露他人消息是否存在。更新过滤再次带双方ID，防止越权。
5. 只把尚未读的目标消息写为服务器当前时间，重复请求成功但updated_count可为0，不覆盖原已读时间。并发设备重复报告也不能把状态变回未读。
6. UpdateMany针对每条文档的更新原子，整个批次不承诺事务性全有或全无；普通失败可重试该批，不依赖Mongo副本集事务来完成首版。
7. 未读数只统计发给本人、尚未读的消息，不能把自己发送的内容算未读。按本页会话ID批量聚合计数，避免每会话一条查询。
8. 在线收到不等于已读。前端应在聊天面板可见、页面非后台且消息实际展示时报告；加载旧历史而未展示的消息不能无条件上报。只看了最新20条而还有旧未读时，剩余计数保留。

Mongo缺失字段使用[$exists](https://www.mongodb.com/docs/manual/reference/operator/query/exists/)兼容，批量更新与原子性参考[updateMany](https://www.mongodb.com/docs/manual/reference/method/db.collection.updatemany/)。本机go-zero1.10.3的mon已提供UpdateMany/CountDocuments接口；尚未调用或查询真实Mongo。

## 第一步协议（用户已保存并静态核对）

目标[apps/im/rpc/im.proto](../../apps/im/rpc/im.proto)，不要改现有字段编号。

在ChatMessage末尾追加：

```proto
int64 read_at = 6; // 接收方已读时间，Unix秒；0表示未读。
```

在Conversation末尾追加：

```proto
int64 unread_count = 5; // 当前用户在此会话收到但尚未读的消息数。
```

在service Im之前追加：

```proto
message MarkMessagesReadRequest {
  int64 user_id = 1; // 当前阅读者，由API从JWT取得。
  int64 friend_user_id = 2; // 消息发送方，也就是当前聊天对象。
  repeated string message_ids = 3; // 本次实际展示的消息ID，一批最多100条。
}

message MarkMessagesReadResponse {
  int64 updated_count = 1; // 本次新标记的条数；重复上报可能是0。
}
```

在现有service Im内部追加：

```proto
rpc MarkMessagesRead(MarkMessagesReadRequest) returns (MarkMessagesReadResponse);
```

用户已保存上述proto，字段编号、请求响应及service方法引用静态一致；尚未生成。本机goctl1.10.2和rpc protoc帮助已核对，支持--name-from-filename；现有im.pb.go/imclient/internal仍没有MarkMessagesRead，旧历史/会话logic存在。下一步用户在项目根目录PowerShell执行：

```powershell
goctl rpc protoc apps/im/rpc/im.proto --go_out=apps/im/rpc --go-grpc_out=apps/im/rpc --zrpc_out=apps/im/rpc --name-from-filename
```

生成后核对internal/logic/markmessagesreadlogic.go、新server/client/pb字段与方法，同时保留既有历史/会话logic及config/svc/YAML。逻辑占位仍不能写已读状态；代理未代生成、构建或启动。

## 后续小步与文件职责（待实现）

| 顺序 | 目标与文件 |
| --- | --- |
| P8-01 | 用户追加上述proto，核对字段与RPC定义 |
| P8-02 | goctl生成RPC骨架，核对pb/client/server及旧业务保留 |
| P8-03 | chatlogtypes.go追加ReadAt；chatlogmodel.go增加批次查询/按消息ID标记/按会话批量计未读，兼容缺失字段 |
| P8-04 | MarkMessagesReadLogic校验/鉴权/幂等写入；历史与会话logic透传ReadAt、组装UnreadCount |
| P8-05 | im.api定义JWT已读HTTP入口与字段，goctl生成并在API logic接入RPC，当前用户只能从JWT读取 |
| P8-06 | 前端实际可见消息分批上报、服务端未读展示、失败重试与刷新同步；明确多页/多端刷新和WS并发时的计数校准方式 |
| P8-07 | 正常/越权/重复/刷新/并发新消息/旧文档/多设备验收，记录真实结果 |

拟议HTTP入口为POST /api/im/messages/:friendUserId/read，body包含messageIds。它尚未加入im.api，不可当作已可调用的接口。返回updatedCount不是整个会话未读数，不应让前端盲目做减法；服务端计数是权威值，具体校准请求随前端步骤确定。不能把服务端基数再加上已有全部WS缓存而重复计数。

拟议调用链：可见消息→JWT HTTP handler→API logic(ctxdata.GetUserID)→IM RPC MarkMessagesReadLogic→ChatLogModel→Mongo；会话查询从Model统计未读后经现有RPC/API返回。svc现已初始化ChatLogModel，首版通常无需新组件或新客户端。

## 必须保留的验证清单

- 17给18发3条，18未查看时服务端会话未读3；18刷新/重登仍为3。
- 18实际查看并上报其中2条，未读变1；重复同一批updatedCount=0，计数不再减少。
- 17不能把自己发出的消息当成“18已读”；第三方不能报告17/18会话。
- 正在上报旧消息时17又发送新消息，新ID不在本批里，不能被误清零；较小ID晚插入也不会因高水位范围被吞掉未读。
- Mongo旧消息缺少readAt可读、可统计、可幂等更新。旧历史默认未读的业务效果需用户验收。
- 18后台标签页或未打开聊天，实时推送不得自动标已读；未展示的旧页不得误报。
- 失败重试不生成重复消息、不将已读时间倒退；多设备的最终状态从服务端刷新恢复，不宣称已实现跨端实时同步。
- 大量未读统计需检查实际索引与查询性能，设计索引时同步Mongo部署文档；本轮未建索引、回填或访问数据库。

## 当前实际状态

只读核对当前代码与参考、核对官方Mongo行为并创建本阶段文档/任务。没有修改proto、Model、logic、前端或运行配置，没有执行goctl、构建、运行/压测、Mongo数据操作或Playwright。上述功能与测试全部待完成。

## P8-02生成结果与下一步Model字段（2026-10-19）

用户已执行生成：markmessagesreadlogic.go存在且仍为占位，imserver/imclient/im.pb.go/im_grpc.pb.go已包含新方法和ReadAt/UnreadCount；原历史与会话logic仍在，config/svc仍含Mongo及UserRpc初始化，入口保持im.go/默认etc/im.yaml。代理只读核对，没有代生成、构建或启动。

下一小步只由用户在apps/im/models/chatlogtypes.go的ChatLog、SentAt下方追加：

```go
// 接收方已读时间，Unix秒；0表示尚未读。
ReadAt int64 `bson:"readAt" json:"readAt"`
```

无需新增集合或修改MySQL，不执行Mongo Model重新生成。本次添加字段后，新建ChatLog未赋值的ReadAt为0，Insert序列化保存；旧文档不会自动回填，解码缺失字段时为0，后续未读筛选还须明确兼容readAt不存在。不要修改chatlogmodelgen.go或pb生成文件来实现字段；已读Model自定义方法下一步放chatlogmodel.go。

当前实际chatlogtypes.go尚无ReadAt，P8-03仍待用户；新字段本身不执行已读更新、不自动向API透传，也不自动修改未读统计。本轮未改业务或数据，未运行测试。
## P8-03 ReadAt已保存，下一步MarkRead（2026-10-19）

实际chatlogtypes.go已由用户追加ReadAt int64及bson/json readAt标签，静态核对正确；chatlogmodel.go仍只有ListByConversation/ListRecentConversations，MarkMessagesReadLogic仍占位。本轮只读核对，没有格式化/构建或业务修改。

下一小步用户在chatlogmodel.go的ChatLogModel接口增加MarkRead(ctx context.Context,userID,friendID int64,ids []bson.ObjectID)(int64,error)，实现放同文件custom Model，额外导入time；context/errors/bson已存在。本机mon.Collection.UpdateMany签名返回(*mongo.UpdateResult,error)，与当前v2驱动一致。

实现按以下固定约束：

- userID是阅读者，friendID是发送人；两者为正且不相等。
- ids限制1..100且不含零ObjectID；RPC后续负责字符串解析、去重及整批存在/方向归属校验。
- 同一过滤同时包含_id in ids、toUserId=userID、fromUserId=friendID，以及readAt=0或readAt缺失。
- 用同一次time.Now()设置readAt=now.Unix()和updateAt=now；只更新未读项，保留已读项原时间，不做upsert。
- UpdateMany错误透传，成功返回ModifiedCount。重复上报0条为合法结果，不能仅凭ModifiedCount=0判定消息不存在。
- 该方法只负责安全方向的条件写；后续另加批量读取方法，供RPC在执行前校验整批消息（防止混入不属于该会话的ID仍部分成功）。当前RPC仍占位，不可宣称接口已实现。

用户保存MarkRead后再检查，后续依次是批量读取、批量未读统计、RPC业务、API与前端。P8-03整体仍未完成；未执行Mongo或真实接口测试。
## MarkRead静态通过，下一步ListByIDs（2026-10-19）

实际用户代码已保存MarkRead接口/custom实现，包含参数限制、ObjectID零值检查、ID/双方方向/未读或缺失过滤、服务器时间、UpdateMany错误和ModifiedCount；静态核对未见明显问题，未执行构建或Mongo测试。MarkMessagesReadLogic仍占位。

下一步在同一chatlogmodel.go接口及custom实现增加ListByIDs(ctx context.Context,ids []bson.ObjectID)([]*ChatLog,error)：限制1..100且非零ID、filter为_id in ids，初始化非nil空切片，m.conn.Find(ctx,&list,filter)，错误透传。已有context/errors/bson足够，不新增导入、不改gen。

此方法是RPC内部校验用的批量读取，不是公开查询他人消息的HTTP接口。它必须包含已读与未读记录，不按readAt过滤；否则重复上报已读ID会被误判不存在。返回顺序不作保证，RPC先去重请求ID，再检查返回数量/每条ID与from/to方向，整批校验通过才调用MarkRead。空结果是空切片nil错误，不自动转ErrNotFound；统一消息不存在/不属于该会话的错误在RPC处理。

用户保存后检查，再进行批量未读统计和RPC业务。P8-03整体仍待完成；代理仅核对、指导、维护文档，没有修改业务、生成、构建、测试或访问数据库。
## ListByIDs静态通过，下一步按会话批量统计未读（2026-10-19）

用户已保存ListByIDs接口/custom实现，1..100/非零ID校验、_id in查询、空切片和错误返回符合设计，不过滤已读，静态核对通过；未构建或访问Mongo。MarkMessagesReadLogic仍占位。

下一步用户在chatlogmodel.go接口/custom实现CountUnreadByConversations(ctx context.Context,userID int64,conversationIDs []string)(map[string]int64,error)。统计仅限当前会话页：userID必须正，最多50个会话（先裁剪多查的1条再调用），空列表返回空map不执行查询，空会话ID报参数错误。当前页无未读的会话不一定出现在map中，Go读取不存在的键默认得到0。

Mongo pipeline：match(toUserId=userID、conversationId in本页IDs、readAt=0或字段缺失)→group(_id=conversationId,count=sum1)。聚合结果解码用局部结构体ConversationID string标签_id、Count int64标签count，再转map；已有context/errors/bson足够，不加依赖或改gen。

仅统计收到的消息，不统计自己的发送，已读排除，旧文档仍计入未读。按一页批量聚合避免RPC为每个会话循环查数据库；不修改现有ListRecentConversations分页顺序。用户保存后再核对并开始RPC标记业务/未读组装。P8-03整体仍待保存/验证，不能将方法指导当实现。
## Model三个方法静态通过，进入RPC标记逻辑（2026-10-19）

用户已保存CountUnreadByConversations接口与聚合实现，正用户/最多50/空列表处理、收件人与会话范围/旧字段兼容、group sum/解码标签/map转换正确；ReadAt、ListByIDs、MarkRead均在。P8-03代码静态完成，但尚无构建或真实Mongo验证；MarkMessagesReadLogic目前仍是占位。

下一步用户仅修改apps/im/rpc/internal/logic/markmessagesreadlogic.go：新增bson、grpc/codes、grpc/status导入，替换方法体为参数校验→ObjectID解析/非零检查→按ObjectID去重→ListByIDs→整批数量及每条from/to归属校验→MarkRead→UpdatedCount响应。保留结构体与New构造函数。

约束：原始message_ids数量先限制1..100，不能通过重复项绕过请求上限；去重后再比较数据库记录数，避免重复ID被误判缺失。无效参数InvalidArgument，缺失/不属于当前聊天统一NotFound，数据库/空指针异常Internal。查询包含已读项，修改0条仍成功。userID来自API后续转入的JWT身份，不在RPC直接读取浏览器上下文。

不要求当前好友关系仍存在：已读历史的权限依据消息收件人与发送人，符合删除好友后保留历史的现有策略。整批校验通过前不写入，更新过滤还会复核方向和未读；多文档更新不保证批次事务原子性，不自动把整个会话清零。RPC完成后仍需历史ReadAt、会话UnreadCount映射，再API/前端，当前不能调用HTTP已读入口。

用户保存RPC后检查；P8-04仍待用户实现，本轮没有业务修改、构建、测试、启动或数据操作。
### P8-04 已读RPC核对与查询字段映射指导

- 已读取markmessagesreadlogic.go，用户已保存参数/数量校验、ObjectID解析去重、ListByIDs整批存在与收发归属校验、MarkRead及UpdatedCount；静态未发现问题，未构建或实际请求验证。
- 历史和会话logic仍未映射ReadAt，未读统计尚未接入。下一步用户在ListChatHistory的ChatMessage及ListConversations的LastMessage增加ReadAt；会话列表循环收集裁剪后本页conversationIDs，一次调用CountUnreadByConversations，成功后按ConversationId填UnreadCount，失败返回Internal而非伪造0。
- 保留参考项目具体消息已读与会话状态的分层，当前单聊用ReadAt及Mongo批量统计，不照搬位图/MQ。本次仅指导及任务/开发文档同步，无业务修改、生成、构建、测试、重启或数据库操作。P8-04待用户保存映射后核对；HTTP/前端及P8-07真实验收仍待办。
### P8-04查询映射核对，P8-05 HTTP定义指导

- 已核对历史/会话/标记已读RPC logic与Model：历史ReadAt、LastMessage.ReadAt、本页裁剪后收集会话ID、一次CountUnreadByConversations及UnreadCount赋值均已保存；统计失败返回Internal，重复标记0条合法。静态未发现本次实现问题，未代执行构建或数据库验证。
- P8-04代码静态齐全，构建和真实验收仍待执行，不将其标为完整验证通过。当前im.api及API logic尚无ReadAt/UnreadCount或标记路由。
- 下一步用户修改apps/im/api/im.api：ChatMessage追加ReadAt int64 json readAt；Conversation追加UnreadCount int64 json unreadCount；新增MarkMessagesReadReq(FriendUserId path friendUserId、MessageIds []string json messageIds)与Resp(UpdatedCount int64)，在现有jwt Auth service追加POST /api/im/messages/:friendUserId/read、handler markMessagesRead。请求不定义UserId，后续API从JWT获取。现有定义保留，保存后核对再指导goctl，不直接编辑生成types/routes。
- 提供项目根go build ./apps/im/rpc/...供用户验证，代理未执行。未改业务、配置、生成或运行。HTTP定义、生成及logic、前端和P8-07验收仍待办。
### P8-05 HTTP定义核对与生成命令指导

- im.api已保存ReadAt、UnreadCount、MarkMessagesReadReq/Resp和现有JWT组内POST标记路由，静态结构正确；routes.go尚无新路由，生成待用户执行。
- 实际核对goctl版本1.10.2与api go --help。指导在E:/code/baiyun执行goctl api go --api apps/im/api/im.api --dir apps/im/api，沿用默认gozero命名。生成后检查markmessagesreadhandler.go/markmessagesreadlogic.go、types.go字段、routes.go路由及JWT，保留已有历史/会话logic、入口/config/svc/运行配置；随后再实现logic及查询字段映射。
- 代理只读核对并维护文档，未执行生成/构建/业务修改/启动/测试；未收到用户构建通过结果，P8构建和真实验收仍待办。
### P8-05 API骨架核对与标记logic指导

- 已核对生成handler/logic/types/routes：新POST路由处于WithJwt组，ReadAt/UnreadCount和标记请求响应均存在；原两个查询logic、入口和ImRpc初始化保留。markmessagesreadlogic仍TODO，原API查询仍未映射ReadAt/UnreadCount。
- 下一步用户在API markmessagesreadlogic增加imclient和ctxdata导入，GetUserID(l.ctx)取得JWT阅读者，再ImRpc.MarkMessagesRead传UserId/FriendUserId/MessageIds，错误原样上交，成功返回UpdatedCount。数量、ObjectID、整批归属及幂等由RPC统一校验；API不接受用户自报阅读者。只完成此方法，下一小步核对并补原查询字段映射。
- 生成骨架静态已存在，不代表业务已完成。代理未执行生成、构建、测试、启动或数据操作，未修改业务/配置，仅维护文档；P8-05完整接入及P8-07实测待办。
### P8-05标记API核对与查询映射指导

- 用户已保存API MarkMessagesReadLogic：ctxdata.GetUserID读取JWT身份，ImRpc传本人/对方/具体消息IDs，错误透传并返回UpdatedCount；静态正确，未构建/实测。
- 实际两个API查询logic仍未赋值ReadAt/UnreadCount。下一步用户在listchathistorylogic.go的types.ChatMessage加ReadAt: record.ReadAt；listconversationslogic.go的types.Conversation加UnreadCount: record.UnreadCount，LastMessage加ReadAt: message.ReadAt。无需重新生成，不修改types或RPC。
- 完成后由用户根目录执行gofmt -w apps/im/api/internal/logic apps/im/rpc/internal/logic及go build ./apps/im/rpc/... ./apps/im/api/...；代理未执行，待结果。前端尚未接入、实时已读通知尚未实现，P8-07仍待真实验证。仅文档同步，无业务/配置修改、构建、重启或数据操作。
### P8-05查询API映射静态完成，进入接口验证指导

- 已核对API历史ReadAt、会话UnreadCount与LastMessage.ReadAt三处映射均已保存；标记接口已有JWT身份到RPC调用。未发现本次映射问题，未构建或请求验证。
- 前端types/im.ts、api/im.ts尚无readAt/unreadCount/标记调用；DesktopWorkspace仍使用页面seen计数，不能用界面当前表现证明持久化已读正确。
- 下一小步先由用户构建IM RPC/API并重启这两项，在Postman以接收者JWT查询历史/会话、挑选对方发给自己的真实未读消息ID、POST标记、重复提交应updatedCount0，再查ReadAt与UnreadCount；不把forwarded或历史查询等同已读。代理未代运行、登录或写库。验证后再接前端可见消息上报及计数校准，P8-07完整异常/并发/多设备验收仍待办。
### P8-06前端持久化已读/未读接入（用户授权修改）

- 用户要求“完善前端后我在前端测试”，已修改前端，未改Go业务、配置、接口定义或数据库。types/im、api/im补标记请求和已读字段；新增readReporter/useVisibleMessageRead，按正文气泡实际视口、本人收件、当前可见标签页上报，250ms合批/去重/最多100条、15秒超时、0条成功、失败提示与重试，离开会话取消并忽略迟到响应。
- 新增unreadCounts/useUnreadCounts，读取已加载页范围的服务端未读快照，5秒轮询/回前台/网络恢复及标记后校准，不把WS缓存条数累加；失败保留旧快照并提示。DesktopWorkspace移除seen清零，搜索不影响合计；ChatPanel保留历史readAt并显示阅读同步结果。发送方没有WS已读事件，重新打开会话刷新历史才能更新“对方已读”。
- 本机Node类型检查通过；node --test tests/recent-conversations.test.cjs tests/conversation-pager.test.cjs tests/read-reporter.test.cjs最终26/26通过（新增9项）；Vite56模块生产构建通过，产物TEMP/baiyun-read-state-20261019-113853。新增测试仅模拟，不是实际DOM/账号/数据库验证。
- Vite localhost:3000根页和新增两个hook模块HTTP200。没有Playwright或真实账号操作，没有调用标记接口/创建消息，未构建/重启Go服务；用户需保证最新IM RPC/API已运行。P8-06代码接入，P8-07真实前后台视口/长分页/重复越权/刷新和多设备验收保持待办。
- 新增docs/development/web-read-state.md（文件职责/链路/知识点/参考差异/运行验证），同步开发索引、原已读文档、web-chat/web-conversations、web README、ROADMAP和交接。下一步用户按新文档双窗口A/B测试，反馈界面与Network结果。无新中间件或部署配置变化。