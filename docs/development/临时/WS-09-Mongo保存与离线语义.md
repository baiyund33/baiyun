# WS阶段09：Mongo保存与离线语义

上一阶段：[好友权限与在线转发](WS-08-好友权限与在线转发.md)。现在解决“连接消失以后，消息还能在哪里找到”。

## 1. 连接和数据库保存的是不同东西

Manager只保存在线连接，程序重启后map就没有了。MongoDB保存消息文档，可以在浏览器关闭、服务重启以后再次查询。

请记住：**WebSocket负责运输，MongoDB负责保留。**

当前消息发送流程已经变成：

```text
校验输入 → 校验好友权限 → 生成会话ID
 → Insert保存消息 → 编码 → 查在线连接 → 推送
 → 回复stored或forwarded
```

保存失败就停止后续推送；保存成功但对方离线，记录仍然存在。

## 2. 为什么models位于im，而不是只在ws下面

目录：[apps/im/models](../../../apps/im/models/chatlogtypes.go)。

WS写入消息，IM RPC读取历史，两者都需要同一个ChatLogModel。把它放服务公共位置，可以共享类型和访问方法。

目录叫models，文件声明却是`package model`。Go导入路径按目录定位，代码使用的包标识按package或显式别名决定。

```go
immodels "baiyun/apps/im/models"
```

immodels是本文件为这个包起的别名，随后写`immodels.ChatLog`。不能用`im.models`表达这次导入。

## 3. 生成器究竟知道哪些字段

项目使用的Mongo骨架命令形式：

```powershell
goctl model mongo --type ChatLog --dir apps/im/models
```

执行目录是项目根目录。本篇用于解释已有骨架，不要求重新执行或覆盖现有文件。

`--type ChatLog`告诉生成器类型名称，不提供完整业务结构。生成器没有从线上Mongo自动推断消息字段。

ID、创建时间、更新时间等模板字段与通用访问骨架由模板提供；ConversationID、FromUserID、ToUserID、Content、SentAt是根据聊天需求补充的业务字段。

## 4. 四个Model文件分工

| 文件 | 职责 |
| --- | --- |
| [chatlogtypes.go](../../../apps/im/models/chatlogtypes.go) | 一条消息的字段和BSON映射 |
| [chatlogmodelgen.go](../../../apps/im/models/chatlogmodelgen.go) | 生成的基础访问方法，例如Insert |
| [chatlogmodel.go](../../../apps/im/models/chatlogmodel.go) | 自定义接口和历史查询方法 |
| [error.go](../../../apps/im/models/error.go) | Model公共错误等定义 |

业务扩展优先放自定义文件，避免下一次生成覆盖手写扩展。

## 5. 用一条记录理解字段

```text
ID：某一条消息的唯一身份
ConversationID：17_18，表示这两人的整段会话
FromUserID：18，这条消息由谁发
ToUserID：17，这条消息给谁
Content：你好
SentAt：服务器记录的Unix秒时间
CreateAt/UpdateAt：数据库模型的创建、更新时间
```

ID区分每条消息；ConversationID把同一聊天里的很多条消息归成一组。它们不能互相替代。

双方按小ID、大ID排序，所以17发18和18发17都落入17_18。否则会被分成两段历史。

`bson:"conversationId"`决定数据库字段名，`json:"conversationId"`决定JSON字段名，Go注释不会自动成为Mongo字段备注。

## 6. ObjectID是什么

`bson.ObjectID`是12字节标识。`.Hex()`把它变成24位十六进制字符串，供前端显示和历史游标使用。

它不像当前MySQL自增int主键，但同样用于识别记录。

`bson.ObjectIDFromHex(beforeID)`检查字符串能否转换成ObjectID。不是查询数据库，也不是确认该消息存在。

ObjectID含时间相关信息，但多进程生成的ID不能保证严格按全局业务时间排序。当前历史按_id排序分页，前端再按SentAt等展示。

## 7. ServiceContext怎样连接Model

WS的ServiceContext保存：

```go
ChatLogModel immodels.ChatLogModel
```

初始化使用配置中的Mongo.Url、Mongo.Db及集合名chat_log。

Url描述服务器与认证信息；Db指定业务数据库；chat_log是集合。`authSource=admin`指定账户认证所在数据库，不代表业务Db是admin的子级。

Mongo数据库之间是并列关系。初始化Model也不等于已经插入一条消息。

连接配置和验证见[MongoDB部署](../../deploy/mongodb.md)。不要把真实连接凭据放进教学文档或提交示例。

## 8. 为什么Insert传&record

当前[SendChatMessage](../../../apps/im/ws/internal/logic/sendmessage.go)的局部片段：

```go
ctx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
defer cancel()
if err := l.svcCtx.ChatLogModel.Insert(ctx, &record); err != nil {
    return nil, errors.New("保存消息失败，请稍后重试")
}
```

ctx限制数据库操作等待时间；cancel释放相关计时资源；&record让Insert可以把新生成的ID等写回这个对象。

成功后`record.ID.Hex()`成为返回消息的ID。ID在内存里生成，并不能证明Insert成功；只有检查返回错误以后，才能继续正常流程。

超时也存在结果不确定的情况：服务器可能已写入，但客户端没有及时收到成功结果。当前没有客户端请求ID和幂等写入，不能盲目自动重试并承诺不重复。

## 9. 为什么编码两次

当前先组装message，Delivery为空，Marshal生成给接收人的chat消息。`omitempty`使空Delivery不出现在JSON中。

随后尝试在线推送，再填Delivery并第二次Marshal，返回给发送人。

| 发送方状态 | 真实含义 |
| --- | --- |
| stored | Insert返回成功，没有连接写入成功 |
| forwarded | Insert返回成功，至少一个接收连接写入未报告错误 |

forwarded不等于浏览器确认接收，也不等于已读。当前没有接收方业务ACK或已读协议。

如果对方有两个窗口，一个写失败、一个成功，仍返回forwarded。

## 10. 离线消息目前怎样取出来

离线时没有targets，但记录已经保存。对方后来打开对应聊天，由历史HTTP接口读取，展示离线期间保存的内容。

这并不是服务器自动扫描所有会话并推送全部未读消息；当前没有完整离线队列、消费确认和重试机制。

历史Model的ListByConversation按conversationId过滤，可加`_id < beforeID`，倒序查询一页。RPC多查一条来判断还有没有下一页，下一篇将串起整条链路。

## 11. 验证边界与自查

用户已确认在线互发正常，Mongo截图支持至少一条消息持久化。完整离线和分页场景还需要实际验证，本文没有连接数据库测试。

- 为什么先保存再推送？
- 为什么消息ID和会话ID不能共用？
- 为什么stored不是发送失败？
- 为什么数据库超时不能直接自动重试？

参考`apps/im/model/chatlogmodel.go`、`chatlogmodelgen.go`及WS会话业务。本项目使用当前mongo-driver/v2和共享ChatLogModel，保留明确的保存/推送状态；历史按ObjectID游标查询，不照搬参考发送时间区间查询。

下一阶段：[前端联动与完整复盘](WS-10-前端联动与完整复盘.md)。
