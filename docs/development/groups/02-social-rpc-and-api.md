# 阶段2：把创建群做成接口

## 先看协议，再看logic

入口定义为 `apps/social/rpc/social.proto` 和 `apps/social/api/social.api`。前者生成RPC server/client，后者生成HTTP handler/types/routes。业务分别写在两个服务的 `internal/logic`。

| HTTP接口 | RPC方法 | 权限 |
| --- | --- | --- |
| POST `/api/social/groups` | `CreateGroup` | 登录用户创建，初始成员须互为好友 |
| GET `/api/social/groups?beforeId=0&limit=20` | `ListGroups` | 只返回本人加入的正常群 |
| GET `/api/social/groups/:groupId/members` | `ListGroupMembers` | 当前成员 |
| POST `/api/social/groups/:groupId/members` | `InviteGroupMembers` | 群主，只邀请双向好友 |
| DELETE `/api/social/groups/:groupId/membership` | `LeaveGroup` | 普通成员退出本人 |
| DELETE `/api/social/groups/:groupId` | `DissolveGroup` | 群主 |

内部 `GetGroupRecipients` 只给IM查询经过授权的当前成员ID，不查询昵称。WS转发和历史权限检查不应该因为用户昵称服务暂时不可用而丧失判断能力。

## JWT是谁读取的

HTTP路由都在现有 `jwt: Auth` 组内。API logic执行：

```go
userID, err := ctxdata.GetUserID(l.ctx)
```

随后把userID传给RPC。请求JSON只有群名、受邀用户ID等业务参数，没有操作者userId。即使浏览器额外写了 `"userId":999`，也不能覆盖服务器从JWT取得的身份。

JWT只回答“你是谁”。是不是群成员、是不是群主、受邀者是否存在，仍由RPC和Model分别检查。

## 创建请求怎样校验

`CreateGroupLogic.CreateGroup`：

1. TrimSpace去除群名首尾空白，长度限制1至64个Unicode字符。
2. `groupIDs`检查操作者有效、初始成员原始数量最多20、成员ID为正且不包含自己；去重并排序。
3. `validateGroupInvitees`通过用户RPC.GetUsers确认所有用户存在，包括创建者。
4. 沿用私聊的双向好友规则，通过 `FriendModel.AreMutualFriends` 一次检查整批关系，避免逐人往返查询。
5. 调用 `Groups.Create` 执行MySQL事务。

空成员列表合法：可以先建只有自己的群，再邀请好友。每群最多100位当前成员，邀请请求每次最多20位。

示例请求（必须使用实际存在、双向好友的用户ID）：

```json
{"name":"学习群","memberIds":[17,18]}
```

## 邀请为什么检查两次群主

RPC先检查，避免非群主触发不必要的用户查询；Model在事务锁群后再次检查，保证真正写入时的状态符合要求。它们分别保护入口流程和数据库写入，不是没有目的地复制判断。

好友关系存在于另一个检查流程中，并不与用户服务、群表形成跨服务大事务。因此好友在检查后被同时删除时，当前已经通过检查的邀请可能完成；后续邀请按新的好友状态判断。

## 成员列表怎样补昵称

`ListGroupMembersLogic`先用 `Groups.Members`检查本人资格，拿到最多100个当前成员，再一次调用用户RPC.GetUsers。缺失的用户资料显示“用户 ID”，不把已有群关系直接删掉；用户RPC整体失败则提示暂不可用。

## 错误怎样到达前端

新增handler使用 `pkg/apierror.Write` 将RPC业务错误转为JSON：

| 情况 | HTTP状态 |
| --- | --- |
| 参数无效 | 400 |
| 身份无效 | 401 |
| 不是成员或群主 | 403 |
| 群不存在或已解散 | 404 |
| 群主直接退出 | 409 |
| 超过群人数限制 | 429 |
| 用户服务不可用 | 503 |
| 未预期内部错误 | 500，返回通用提示，不回显数据库内部内容 |

旧好友接口的错误处理方式保持原样。本版内部RPC仍应部署在受控网络，不能把传入RPC的user_id当作互联网端身份验证替代。

## 本轮生成

在项目根执行了：

```powershell
goctl rpc protoc apps/social/rpc/social.proto --go_out=apps/social/rpc --go-grpc_out=apps/social/rpc --zrpc_out=apps/social/rpc --name-from-filename
goctl api go --api apps/social/api/social.api --dir apps/social/api
```

已有好友logic与正式YAML保留，生成了新增群方法。首次生成RPC时当前终端PATH中没有go，失败后仅为命令进程补充Go/bin和go/bin，再重新生成成功；没有修改持久PATH或用手写gRPC替代goctl。
