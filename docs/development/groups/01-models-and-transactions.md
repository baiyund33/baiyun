# 阶段1：两张表和一条事务

先阅读实际文件：

1. `apps/social/rpc/models/chat_group.sql`
2. `apps/social/rpc/models/group_member.sql`
3. `apps/social/rpc/models/groupstore.go`
4. 再快速查看生成的 `chatgroupmodel_gen.go`、`groupmembermodel_gen.go`。

## 为什么不是一张表

群9有三位成员时，数据类似：

```text
chat_group
id  name    owner_user_id  status
9   学习群   16             0

group_member
group_id  user_id  role
9         16       1
9         17       0
9         18       0
```

群表只出现一次；成员每人一行。不要把成员保存成“16,17,18”字符串，否则判断某人是否在群中、并发加入、唯一约束和分页都会更难。

| 字段或约束 | 用途 |
| --- | --- |
| `chat_group.status` | 0正常，1已解散；保留群记录，不重用旧群ID |
| `owner_user_id` | 群主用户ID，不是成员行的主键 |
| `group_member.role` | 1群主，0普通成员，与群主字段由当前写入流程保持一致 |
| `uk_group_user(group_id,user_id)` | 同一个用户在同一个群只能有一条当前成员记录 |
| `idx_user_group(user_id,group_id)` | 用本人ID查已经加入的群 |
| `created_at` | 群创建时间或本次入群时间，数据库生成 |

没有跨用户服务表的外键，用户是否存在通过用户RPC确认，不绕过用户服务直接读取其表。

## 生成文件和手写文件如何分工

goctl生成两张表的基本Insert/FindOne/Update/Delete；业务不应该直接用生成Delete删除群，因为“解散群”还需要处理成员关系。

`GroupStore`是针对多表业务的数据访问接口：

| 方法 | 做什么 |
| --- | --- |
| `Create` | 同事务创建群、群主和初始成员 |
| `List` | JOIN成员表，只查询本人所在的正常群，按群ID倒序分页 |
| `Members` | 同一事务校验群正常与本人资格，再返回当前成员快照 |
| `Invite` | 锁群、校验群主、去掉已有成员、检查100人上限，再插入 |
| `Leave` | 锁群，拒绝群主直接退出，删除本人成员关系并检查影响行数 |
| `Dissolve` | 锁群，校验群主，更新群状态并删除当前成员关系 |

## 创建为什么用事务

核心代码位于 `groupStore.Create`：

```go
m.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
    conn := sqlx.NewSqlConnFromSession(session)
    groups := NewChatGroupModel(conn)
    members := NewGroupMemberModel(conn)
    // 两个Model的写入都使用这个conn。
    // 返回nil：提交；返回error：回滚。
    return nil
})
```

这段是概念摘录，不是需要复制的完整实现。实际代码先插入群并获取LastInsertId，再插入成员，最后读取完整群资料。成员批量插入中任意一条失败时，群和整批成员一起回滚。

重要的不是“代码写在回调里”，而是所有操作都绑定了同一个session。若在回调里仍然使用普通连接构造的Model，就可能逃出事务。

## `FOR UPDATE`保护什么

`lockedGroup`锁住群9的那一行。所有成员变更先取得同一把数据库行锁，因此两个邀请请求不能都读取“还剩1个位置”后各加入1人而突破100人。

当前 `Members` 也通过同样的群行锁取得一致快照，因此成员读取会与变更短暂串行。本版优先易理解和正确性；不是为超大热门群设计的无锁高吞吐方案。

重复邀请已有成员在Model中不会重复插入，也不额外占容量。RPC仍会要求请求中的受邀者当前是群主的双向好友；好友关系已经变化时，会先拒绝新邀请请求。

## 真实生成命令

执行目录为项目根，使用goctl1.10.2；本轮已执行：

```powershell
goctl model mysql ddl -src apps/social/rpc/models/chat_group.sql -dir apps/social/rpc/models
goctl model mysql ddl -src apps/social/rpc/models/group_member.sql -dir apps/social/rpc/models
```

DDL生成时提示部分必填列建议DEFAULT，这只是建议；ID、群名等字段仍要求业务明确填写，不为其提供可能掩盖错误的默认业务值。服务器建表与生成Go文件是两个独立动作，生成代码不会在云数据库创建表。

## 为什么增加两个批量方法

`FriendModel.AreMutualFriends`使用friend表与自身JOIN，一次检查整批双方好友关系；不是邀请20人时串行查40次数据库。`GroupMemberModel.InsertBatch`用多个(?,?,?)占位符一次插入成员，值全部作为参数传入，不将用户输入拼入SQL。

InsertBatch仍通过绑定session的GroupMemberModel执行，所以批量优化不会脱离事务。Create使用生成的群Insert/FindOne和手写成员InsertBatch；Invite先去掉已有成员，再在锁内检查容量并批量插入。排序的是成员ID，便于保持稳定写入顺序，不会修改用户身份。

测试依赖go-sqlmock v1.5.2已在go.mod声明，仅用于本地database/sql模拟，未新增服务器组件。SQL mock验证调用顺序/提交回滚，不等于已做真实MySQL并发压力验证。