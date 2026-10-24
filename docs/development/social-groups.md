# 基础群聊开发

更新：2026-10-20。用户重新授权代理实现群聊，此前搁置及仅设计的记录已被本次开发替代。创建、列表、成员、邀请、退出、解散、文字群消息保存/广播、历史与前端已接入，本地模拟验证及构建通过；真实MySQL建表、服务重启和三账号验收未执行。

请从[群聊分阶段学习入口](groups/README.md)开始。文档按老师讲解顺序拆成整体流程、数据表与事务、RPC/API、WS广播、消息隔离、前端与运行验收六部分，使用当前真实函数名和文件路径。

首版使用社交服务MySQL管理群/成员、IM服务Mongo保存消息，保持goctl model + sqlx，不引入GORM或新的部署组件。群主可邀请双向好友或解散，普通成员可退出；群主不能直接退群。最多100人，每批邀请20人。新成员可查看既往历史，退出/解散后不能发起新的发送/查询；在途快照和已下载历史不撤回。

群逐成员已读/未读、群主转让、管理员/踢人、审批、多WS实例广播及发送幂等不在本版范围；不复用单聊ReadAt假装全员已读。既有单聊逻辑继续保留。

## 关键入口

- 协议：[social.proto](../../apps/social/rpc/social.proto)、[social.api](../../apps/social/api/social.api)、[im.proto](../../apps/im/rpc/im.proto)、[im.api](../../apps/im/api/im.api)。
- 事务：[groupstore.go](../../apps/social/rpc/models/groupstore.go)。
- 创建逻辑：[creategrouplogic.go](../../apps/social/rpc/internal/logic/creategrouplogic.go)。
- 广播：[sendgroupmessage.go](../../apps/im/ws/internal/logic/sendgroupmessage.go)。
- 历史：[listgrouphistorylogic.go](../../apps/im/rpc/internal/logic/listgrouphistorylogic.go)。
- 前端：[GroupWorkspace.tsx](../../web/src/components/GroupWorkspace.tsx)。
- 运行：[建表与界面验收](groups/05-web-and-verification.md)。

没有在真实服务器执行SQL、登录账号或创建群/群消息；本地mock和测试WebSocket不等同云部署验收。单聊P8-07、P7历史待办和完整Docker部署准备继续保留，不能据此将整个P8/P9标完成。
