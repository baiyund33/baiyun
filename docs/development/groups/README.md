# 群聊模块学习入口

更新：2026-10-20。基础群聊代码、前端与本地模拟验证已实现；服务器两张MySQL表尚未执行创建，未进行真实账号端到端验收，也没有自动重启正在运行的旧后端。不要把“代码写完”理解成“云服务器群聊已经可用”。

建议按下面顺序阅读，每次读完一篇再看对应代码：

| 阶段 | 文档 | 这一步要弄明白什么 |
| --- | --- | --- |
| 0 | [整体流程](00-overview.md) | 群资料、成员、消息分别由谁管理 |
| 1 | [表与事务](01-models-and-transactions.md) | 为什么分两张表，为什么创建群需要事务 |
| 2 | [社交RPC与HTTP](02-social-rpc-and-api.md) | JWT、成员资格、群主权限怎样逐层校验 |
| 3 | [WebSocket群消息](03-websocket-broadcast.md) | 一条消息怎样保存一次、发给多个人和多条连接 |
| 4 | [历史消息](04-history-and-isolation.md) | 为什么用group_9，如何防止群消息混入私聊 |
| 5 | [前端、运行和验证](05-web-and-verification.md) | 从建表到界面操作，如何验证正常和异常流程 |

已实现：创建群、群列表分页、成员列表、群主邀请互为好友的用户、普通成员退出、群主解散、在线文字群聊、Mongo保存和向上滚动查询历史。最多100人，每批最多邀请20位好友。

本版未实现：管理员/踢人、群名修改、群主转让、主动申请入群及审批、附件、群逐成员已读与群未读徽标、多实例跨节点广播、发送幂等和自动重发。群已读不能复用单聊的一条ReadAt字段。已有单聊的已读/未读继续保留，群聊使用独立入口。

参考来源：`E:/code/go-zero-im/easy-im-master/go-im/apps/social/rpc` 的 `social.proto`、`internal/server/socialserver.go`、`internal/logic/groupcreatelogic.go`、`groupuserslogic.go`、`grouplistlogic.go`、`internal/config/config.go`、`internal/svc/servicecontext.go`、`models/social_model.go`，以及 `apps/im/ws/internal/handler/conversation/conversation.go` 的群消息分支。

借鉴“群与成员分开、创建群事务、按当前成员转发”的设计。当前项目继续使用goctl model与sqlx，没有照搬GORM、字符串ID、缓存服务或MQ；邀请增加群主权限和双向好友检查，成员列表先校验本人资格，列表使用JOIN避免逐群查询。本版仅单个WS实例，与当前连接管理器部署方式一致。
