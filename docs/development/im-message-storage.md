# IM 消息存储接入

前端无限滚动已由代理按授权接入（2026-10-14）：GET历史API首屏20、上滚beforeId分页、ID合并、锚点及请求取消。TypeScript/Vite构建通过；未运行浏览器/HTTP/数据库验证，后端实现仍仅静态核对。详见[前端聊天](web-chat.md)。自动全量离线同步/接收确认仍待后续，不能以历史查询代替可靠消息投递。

2026-10-14 API骨架核对：im.api生成handler/types/routes/logic/im.go；Config已有Auth定义，Port8891已设，正式yaml无Auth/ImRpc，Config/svc无ImRpc客户端。下一步用户在Config增加zrpc.RpcClientConf、YAML Auth与云etcd/im.rpc、svc imclient.Im与NewIm初始化；API不直接初始化Mongo。参考im/api/internal/config与svc以及现有social API，未来JWT用户身份→RPC→Model。当前logic仍空，未构建/运行；API部署说明已创建。

P7-02骨架核对：im.proto、im.go、im/im.pb.go、im_grpc.pb.go、imclient以及ListChatHistoryLogic已实际生成，logic为空。Config仅RpcServerConf/svc仅Config；运行yaml仍8080和本机etcd默认值，与现有服务冲突，下一步用户修改8082/云etcd/im.rpc、加入Mongo及ChatLogModel初始化，共享WS业务库与chat_log。未代改业务、生成或构建。部署记录[IM RPC](../deploy/im-rpc.md)已建立。

2026-10-14历史RPC协议指导：实际apps/im/rpc尚不存在，参考im/rpc/im.proto与getchatloglogic.go（消息Model查询并转协议结构），本项目改为ListChatHistory及ID游标分页。计划请求user_id（API从JWT获取）、friend_user_id、before_id、limit；返回repeated ChatMessage list、next_cursor、has_more，消息ID为Mongo ObjectID字符串。会话ID由服务端排序双方ID生成，不对外直接接受任意会话ID。页大小拟默认20、最大50，查询limit+1判断hasMore，兼容当前Model100上限。尚未创建协议/生成服务/实现权限/运行；下一步用户根目录使用goctl rpc protoc及--name-from-filename生成，随后配置8082、Mongo及im.rpc服务发现。

2026-10-14最新：后端消息ID和离线保存已实际接入；SendChatMessage校验/权限通过后先Insert再Get目标连接，零成功返回stored，至少一连接写成功返回forwarded。接收方JSON在delivery赋值前编码，发送方再次编码附状态。只静态核对，未构建或验证实际数据写入。前端已由代理按用户要求接ID去重及状态展示，类型/打包通过；离线补取仍未实现。

下一步P7-02用户在chatlogmodel.go新增ListByConversation(ctx,conversationID,beforeID,limit)方法，按conversationId过滤、_id倒序、可选_id小于beforeID查询旧消息。采用v2 bson/options.Find，limit默认20/最大100；查询无数据返回空切片，数据库错误返回err。借鉴参考chatlogmodelgen.go ListBySendTime的会话过滤和Find，改为ID游标避免仅秒时间分页漏同秒记录；ObjectID顺序不代表严格跨实例发送顺序。RPC/API后续从验证身份和目标ID生成会话ID，不能信任客户端直接指定其他会话；查询索引及路由仍待实现。生成文件不新增自定义查询。

更正：此前将Collection.DeleteOne的返回类型误认为Model.DeleteOne。实际mon.Model.DeleteOne返回(int64,error)，已在框架内提取DeletedCount。生成代码原return res,err正确；用户应恢复该写法。当前res.DeletedCount导致错误，不能宣称Model检查通过。驱动依赖已补齐；本轮未改业务或构建。

后续核对：Config.Mongo.Url/Db及正式YAML字段已存在（未输出真实值/未验证Go连接），用户mongosh show dbs成功。消息Model仍不存在；下一步用户在根目录生成 `goctl model mongo --type ChatLog --dir apps/im/models`，共享目录供WS和后续查询使用。Mongo生成命令以类型名生成骨架，不从MySQL DDL读取消息字段；生成后再补结构字段并核对v2导入、构造函数和实际文件名。此轮只指导，不计Model生成完成。

2026-10-13：P7-01指导阶段，MongoDB服务器部署结果尚未确认；当前Go未接入Mongo配置或Model，不把指导视为完成。在线互发由用户确认正常。

## 参考与差异

已读参考go-im/apps/im/ws/internal/config/config.go、internal/svc/servicecontext.go、model/chatlogtypes.go和chatlogmodel.go。借鉴Mongo.Url/Db配置及共享消息Model，当前先接消息存储，后续历史查询/离线补取，不直接加入参考Kafka或群聊状态。

本项目go-zero v1.10.3的core/stores/mon实际导入go.mongodb.org/mongo-driver/v2；参考使用旧驱动导入。后续以本机goctl生成和本项目依赖为准，不照抄旧primitive.ObjectID导入。本机goctl model mongo --help已核对，支持-type/-dir/-easy等；未执行生成。

## 当前具体步骤

用户在apps/im/ws/internal/config/config.go的Config内新增Mongo结构，Url string用于连接URI，Db string用于业务库名；在etc/im.yaml和im.example.yaml同步Mongo.Url/Db。示例只使用占位凭据，业务库计划baiyun_im。当前初始化管理员使用admin认证库，因此连接URI含authSource=admin，认证库与业务库不同。密码包含URI保留字符时需编码，不能直接拼接原字符。

WS当前进程仍使用临时im-runtime.yaml，修改仓库im.yaml不会自动生效。后续用户修好正式配置的地址引号后，使用-f apps/im/ws/etc/im.yaml启动；避免用尚未补Mongo字段的旧临时配置重启。此轮不指导立即重启，不修改现有在线发送行为。

下一步依次生成消息Model、补消息字段、ServiceContext共享初始化、SendChatMessage先保存再尝试推送。离线仍报错/消息尚未持久化，Config声明不代表数据库连接成功。历史查询与补取需要消息ID、游标和接收确认，均待后续实现。

## 学习要点及验证

Config声明读取什么，YAML提供实际值，ServiceContext创建实际依赖；目前仅指导前两项。Mongo业务库和集合可以随写入创建，不需要MySQL式建表DDL，但后续应按实际查询创建索引。

部署与认证详见[MongoDB部署](../deploy/mongodb.md)。没有构建、运行测试、数据库操作或业务文件修改；部署健康、应用连接、保存消息和离线补取分别记录验证结果。

更正：此前将Collection.DeleteOne的返回类型误认为Model.DeleteOne。实际mon.Model.DeleteOne返回(int64,error)，已在框架内提取DeletedCount。生成代码原return res,err正确；用户应恢复该写法。当前res.DeletedCount导致错误，不能宣称Model检查通过。驱动依赖已补齐；本轮未改业务或构建。

P7-01下一步字段：已核对Delete恢复return res,err，错误修正完成（仅静态，未构建）。ChatLog仍只有ID与时间，指导用户在chatlogtypes.go补ConversationID、FromUserID、ToUserID、Content、SentAt，bson存储名与json外部名明确；保留生成ID/CreateAt/UpdateAt和v2导入。不预先加入群聊/已读/投递状态。ConversationID拟按较小ID_较大ID稳定生成，实际构造留保存逻辑步骤。尚未补字段/ServiceContext/持久化，未代改业务或执行命令。

2026-10-14静态核对：ChatLog五个业务字段已实际补齐；ServiceContext未接Model，指导用户导入immodels "baiyun/apps/im/models"、增加ChatLogModel immodels.ChatLogModel及构造器初始化到chat_log集合。包实际名model所以显式别名避免混淆。只指导，尚未构建/初始化/保存。下一步SendChatMessage先存储再推送，暂不修改现有在线协议。

2026-10-14 ServiceContext复核：immodels别名、ChatLogModel接口字段、NewChatLogModel(c.Mongo.Url,c.Mongo.Db,"chat_log")实际存在且一致，静态通过，未构建/连接验证。下一步分小步仅给当前在线消息加持久化：保留校验→权限→在线检查，在消息组装前按小ID_大ID生成会话ID、组装ChatLog，以5秒context超时Insert；失败停止发送，成功复用record.SentAt组装现有ChatMessage并继续推送。离线仍按原规则拒绝，先验证在线存储再调整离线语义与消息ID/历史/补取。保存成功但推送失败仍保留记录，无自动重发/去重，后续必须明确状态。未代改业务/执行构建。

2026-10-14在线存储复核：SendChatMessage实际实现了会话ID排序、ChatLog组装、5秒超时Insert以及保存后推送，保存/推送使用同一SentAt，静态通过；尚未构建或验证Mongo实际插入。在线检查仍在Insert之前，离线不存储。下一步先给types.ChatMessage增加ID string json:id，并在组装时赋record.ID.Hex()，将数据库消息标识传给客户端，为后续历史/补取去重准备；前端当前忽略新增字段，尚不做去重。暂不修改离线语义，避免将存储成功错误展示为已转发。保存成功推送失败依旧保留记录，现无重试幂等。未代改业务或运行命令。

2026-10-14消息ID复核：ChatMessage.ID与record.ID.Hex()已实际接入，静态正确，未构建/存储测试。下一步用户实现离线也保存：移除Insert前的targets/离线拒绝，将Get移到编码后；所有推送失败不再返回业务失败（消息已保存），发送方响应增加delivery stored/forwarded，接收方仍原chat消息。成功写至少一连接为forwarded、不等于收到/已读；零成功为stored。前端ChatPanel当前sent文案需同步改服务器已保存，不能继续笼统已转发。离线自动补取/可靠重试/去重尚未实现。仅指导未改业务或启动。

2026-10-14无限滚动需求核对：ListByConversation已实际实现conversationId过滤/_id游标倒序/limit；Model无需为上滚重写。当前apps/im只有WS与models，无历史RPC/API，im.api仅/ws，前端无法查询Mongo历史，因此仍需新增后端查询入口，不满足用户仅前端条件。本轮未代改前后端。后续接口从JWT取当前用户、目标用户生成会话，返回list/nextCursor/hasMore；前端首屏最新20条、向上加载、ID去重、保持滚动锚点、非底部收到消息不强制拉到底。历史加载不等于完整离线补取确认。下一步用户先定义IM历史RPC，再生成/实现API。

P7-02配置复核：Config.Mongo和ChatLogModel初始化正确，正式WS/RPC Mongo URI及Db一致（仅比较、不输出凭据），Key im.rpc存在；ListenOn仍0.0.0.0:8080，需用户改8082避免用户RPC冲突。ListChatHistory仍为空。下一步用户实现正数且不同双方ID、limit默认20范围1..50、beforeID合法ObjectID，服务端排序生成会话ID，调用Model多查一条，裁剪并返回list/nextCursor/hasMore。响应按_id倒序，前端后续反转展示。未来API当前user_id只从JWT读取；删除好友后的历史读取规则与发送权限分开处理，当前查询限自己参与的会话。未改业务/构建/运行。

2026-10-14历史RPC复核：参数/游标校验、limit+1、裁剪与NextCursor/HasMore已正确实现，8082已修正（静态，未构建/实测）。apps/im/api不存在。下一步用户创建im.api定义GET /api/im/messages/:friendUserId，path friendUserId、form beforeId optional/limit default20，响应消息列表/nextCursor/hasMore，@server jwt:Auth。当前用户身份不出现在请求中，API后续从JWT取。参考im/api/im.api和现有social.api，采用GET查询参数、ID游标、值切片及项目Auth命名，不复制参考客户端conversationId。用户goctl api go生成后再配置8891/Auth/ImRpc并实现logic；本轮未创建业务或生成。

2026-10-14历史API客户端静态复核：Config.ImRpc/svc imclient.Im/NewIm已实际接入，JWT路由已生成。下一步用户在listchathistorylogic.go复用pkg/ctxdata.GetUserID取身份，调用ImRpc.ListChatHistory透传friendUserId/beforeId/limit，再转为[]types.ChatMessage及nextCursor/hasMore；请求不接受当前用户ID，RPC处理分页参数校验。参考IM API getchatloglogic.go的RPC映射与现有social listfriends身份封装，避免照抄参考客户端conversationId。未修改业务/运行，完成后再接前端代理与上滚历史。

2026-10-14历史API logic静态核对通过：从ctxdata.GetUserID读取身份，透传目标/游标/limit到ImRpc，返回值切片/nextCursor/hasMore。未构建或HTTP验证。下一步用户补前端types/im.ts（消息/分页响应）、api/im.ts复用request携带JWT和AbortSignal、Vite /api/im→8891代理；现有三个均不存在。此步只请求层，不等于无限滚动已完成；后续hook按目标重置/中止旧请求、ID去重、首屏反转、顶部触发及滚动锚点。API无令牌默认401空正文，request已有兼容，统一回调可后续沿用社交入口。未代改业务或运行。

2026-10-14用户提供MongoDB界面截图：可见一条conversationId为17_18、发送18到17的消息记录，以及正文/发送时间/创建更新时间。这支持至少一条消息已持久化（用户截图证据），不等于完整分页/离线补取验证。用户问字段备注：Go注释不会写入BSON，bson标签仅映射字段名；Mongo集合不是MySQL列定义COMMENT。可另用JSON Schema description记录模式说明，当前未添加校验器，不承诺客户端展示。参考Mongo官方JSON Schema文档。本轮未改业务或数据库。
