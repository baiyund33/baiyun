```go
// ListByConversation 查询会话消息，按ID从新到旧分页。  
func (m *customChatLogModel) ListByConversation(  
    ctx context.Context, conversationID, beforeID string, limit int64) ([]*ChatLog, error) {  
    if limit <= 0 || limit > 100 {  
       limit = 20  
    }  
  
    filter := bson.M{  
       "conversationId": conversationID,  
    }  
  
    // 首次查询不传游标；后续查询比上一页更旧的消息。  
    if beforeID != "" {  
       // 将24位十六进制字符串转换为 bson.ObjectID       // bson.ObjectID是一个长度为12的字节数组，  
       id, err := bson.ObjectIDFromHex(beforeID)  
       if err != nil {  
          return nil, ErrInvalidObjectId  
       }  
       filter["_id"] = bson.M{"$lt": id}  
    }  
  
    list := make([]*ChatLog, 0)  
    err := m.conn.Find(  
       ctx,  
       &list,  
       filter,  
       options.Find().  
          SetSort(bson.D{{Key: "_id", Value: -1}}).  
          SetLimit(limit),  
    )  
    if err != nil {  
       return nil, err  
    }  
    return list, nil  
}
```
这个方法的作用是：**查询指定会话的消息，按 `_id` 从大到小排列；传入 `beforeID` 时，只查询该 ID 之前的消息。** 它采用的是“游标分页”，不用 `skip` 跳过前面的记录。

下面结合你项目的实际文件逐段解释。

**1. 方法声明**

```go
// ListByConversation 查询会话消息，按ID从新到旧分页。
func (m *customChatLogModel) ListByConversation(
	ctx context.Context, conversationID, beforeID string, limit int64,
) ([]*ChatLog, error) {
```

- 注释说明方法用途，不参与执行。
- `(m *customChatLogModel)`：接收者，表示这是 `customChatLogModel` 的方法，内部通过 `m` 访问数据库连接。
- `ctx`：携带查询的取消、超时等信号。
- `conversationID`：查哪个会话，例如 `"17_18"`。
- `beforeID`：分页位置，空字符串表示第一次查询。
- `limit`：最多查询多少条。
- `[]*ChatLog`：返回消息指针的切片。
- `error`：返回查询或参数转换错误。

[chatlogmodel.go](E:/code/baiyun/apps/im/models/chatlogmodel.go) 中，`customChatLogModel` 嵌入了 `*defaultChatLogModel`：

```go
type customChatLogModel struct {
	*defaultChatLogModel
}
```

因此它可以直接访问嵌入类型中的 `conn`。这个 `conn` 是 **go-zero 封装的 `*mon.Model`**，负责操作 MongoDB 集合。

**2. 设置查询数量**

```go
if limit <= 0 || limit > 100 {
	limit = 20
}
```

如果数量小于等于 0，或者超过 100，就改为默认查询 20 条。

注意，这里是**重置为 20**，不是把超出上限的数量截成 100。

**3. 创建查询条件**

```go
filter := bson.M{
	"conversationId": conversationID,
}
```

`bson.M` 可以理解为表示 BSON 对象的 Go map；BSON 是 MongoDB 存储文档使用的数据格式。

假设 `conversationID == "17_18"`，条件就是：

```go
{ conversationId: "17_18" }
```

相当于 SQL 的：

```sql
WHERE conversationId = '17_18'
```

这里为什么写 `"conversationId"`，而不是 `"ConversationID"`？

因为 [chatlogtypes.go](E:/code/baiyun/apps/im/models/chatlogtypes.go) 的字段定义是：

```go
ConversationID string `bson:"conversationId" json:"conversationId"`
```

`ConversationID` 是 Go 字段名，`bson:"conversationId"` 指定了 MongoDB 中的字段名。**查询条件要使用数据库字段名。**

保存消息时，[sendmessage.go](E:/code/baiyun/apps/im/ws/internal/logic/sendmessage.go) 会把双方用户 ID 按大小排列，再拼成会话 ID。因此 17 发给 18、18 发给 17，都使用 `"17_18"`，这个查询能查出双方的消息。

**4. 判断是否查询下一页**

```go
if beforeID != "" {
```

只有传入分页位置，才增加“查询更旧消息”的条件。

第一次查询：

```go
beforeID = ""
```

后续查询：

```go
beforeID = 上一页返回的分页游标
```

**5. 把字符串转换为 ObjectID**

```go
id, err := bson.ObjectIDFromHex(beforeID)
```

前端和 RPC 传递的 ID 是 24 位十六进制字符串，MongoDB 中的 `_id` 则是 `bson.ObjectID` 类型，内部占 12 字节。

这里把字符串转换成数据库使用的类型。例如：

```go
// 展示和传输时：ObjectID → 字符串。
textID := record.ID.Hex()

// 查询时：字符串 → ObjectID。
id, err := bson.ObjectIDFromHex(textID)
```

两者是相反方向的转换。**字符串和 ObjectID 是不同类型，查询时要匹配数据库实际存储的类型。**

```go
if err != nil {
	return nil, ErrInvalidObjectId
}
```

如果字符串长度不正确，或者包含非十六进制字符，就直接返回项目定义的错误，后面的数据库查询不会执行。

这里返回的两个值分别是：

```text
nil                  → 没有消息结果
ErrInvalidObjectId   → 游标格式错误
```

**6. 添加 ID 范围条件**

```go
filter["_id"] = bson.M{"$lt": id}
```

$lt 表示“小于”。添加后，条件变成：

```go
{
  conversationId: "17_18",
  _id: { $lt: ObjectId("上一页的游标") }
}
```

两个条件同时生效：

```go
属于 17_18 会话，并且 _id 小于游标
```

用简化的数字 ID 理解：

```text
全部消息：105、104、103、102、101

第一页取3条：105、104、103
下一页游标：103

条件 ID < 103
第二页结果：102、101
```

使用严格“小于”，就不会把上一页最后一条 `103` 再查一次。

**7. 初始化结果切片**

```go
list := make([]*ChatLog, 0)
```

创建长度为 0 的切片，准备接收查询结果。

其中：

```text
ChatLog   → 一条消息的结构体
*ChatLog  → 指向一条消息的指针
[]*ChatLog → 多条消息的指针组成的切片
```

这里的 `0` 是初始长度，**不代表只能保存 0 条消息**。后面的查询会填充它。

**8. 执行查询**

```go
err := m.conn.Find(
	ctx,
	&list,
	filter,
	options.Find().
		SetSort(bson.D{{Key: "_id", Value: -1}}).
		SetLimit(limit),
)
```

四个参数分别是：

|参数|作用|
|---|---|
|`ctx`|控制查询的取消和超时|
|`&list`|告诉查询方法把结果写到哪里|
|`filter`|指定要查询哪些文档|
|`options.Find()...`|指定排序和数量限制|

为什么传 `&list`？

因为 `Find` 需要修改调用者的切片，**把解码后的消息写回 `list`**，所以传切片的地址。

`ChatLog` 中的 BSON 标签用于解码，例如：

```go
ID      bson.ObjectID `bson:"_id,omitempty"`
Content string        `bson:"content"`
```

数据库文档中的 `_id` 会写入 `ID`，`content` 会写入 `Content`。

**9. 设置排序**

```go
options.Find().
	SetSort(bson.D{{Key: "_id", Value: -1}}).
	SetLimit(limit)
```

- `options.Find()`：创建查询选项。
- `SetSort(...)`：设置排序规则。
- `Key: "_id"`：按 `_id` 排序。
- `Value: -1`：降序，从大到小；`1` 则表示升序。
- `SetLimit(limit)`：限制最多返回多少条。

`bson.D` 是**有顺序的 BSON 字段列表**。排序可能涉及多个字段，先按谁排、再按谁排很重要，所以使用 `bson.D`。

这些方法返回查询选项构建器，所以能连续调用；此时只是配置选项，真正查询发生在 `m.conn.Find(...)`。

**10. `Find` 内部做了什么**

你当前 go-zero 的封装核心是：

```go
cur, err := m.Collection.Find(ctx, filter, opts...)
if err != nil {
	return err
}
defer cur.Close(ctx)

return cur.All(ctx, v)
```

执行过程是：

```go
调用 MongoDB 查询
    ↓
得到数据库游标 cur
    ↓
cur.All 把结果解码到 &list
    ↓
关闭游标，释放资源
```

这里有两个“游标”，要区分：

- `beforeID`：业务分页游标，表示下一页从哪里继续。
- `cur`：数据库查询游标，用来读取这一次查询的结果。

因此你的 model 方法不需要自己遍历或关闭 `cur`，封装已经处理了。

**11. 返回结果**

```go
if err != nil {
	return nil, err
}
return list, nil
```

如果数据库查询或结果解码失败，返回错误；成功则返回消息列表。

没有匹配消息时，返回空列表，**不是“记录不存在”的错误**。

最后，结合 [listchathistorylogic.go](E:/code/baiyun/apps/im/rpc/internal/logic/listchathistorylogic.go)，调用方实际上会多查一条：

```go
records, err := l.svcCtx.ChatLogModel.ListByConversation(
	l.ctx, conversationID, beforeID, limit+1,
)
```

例如用户要 20 条，model 查 21 条。logic 据此判断：

```text
查到21条 → 返回前20条，hasMore=true
查到20条或更少 → 全部返回，hasMore=false
```

有下一页时，logic 取**实际返回的最后一条消息 ID**作为 `nextCursor`，供下次传回 `beforeID`。

需要注意：这个方法严格按 `_id` 排序。ObjectID 通常具有大致的生成时间顺序，但跨进程或同秒生成时，不能保证精确的发送时间顺序；因此“从新到旧”在这里具体指 **ID 从大到小**，不是直接按 `SentAt` 排序。

