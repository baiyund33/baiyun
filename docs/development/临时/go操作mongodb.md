| 方法                 | 用途                  | 返回值          |
| ------------------ | ------------------- | ------------ |
| `FindOne`          | 查询一条文档，解码到传入的结构体    | `error`      |
| `InsertOne`        | 插入一条文档              | 插入结果、`error` |
| `InsertMany`       | 批量插入文档              | 插入结果、`error` |
| `UpdateOne`        | 修改一条符合条件的文档         | 修改结果、`error` |
| `UpdateMany`       | 修改所有符合条件的文档         | 修改结果、`error` |
| `UpdateByID`       | 根据 `_id` 修改文档       | 修改结果、`error` |
| `DeleteOne`        | 删除一条符合条件的文档         | 删除数量、`error` |
| `DeleteMany`       | 删除所有符合条件的文档         | 删除数量、`error` |
| `CountDocuments`   | 统计符合条件的文档数量         | 数量、`error`   |
| `FindOneAndUpdate` | 修改一条文档，并读取该文档       | `error`      |
| `ReplaceOne`       | 替换整条文档，保留 `_id`     | 修改结果、`error` |
| `Aggregate`        | 分组、统计等聚合查询，解码到传入的变量 | `error`      |

以下示例中的 `id` 是已经转换好的 `bson.ObjectID`，代码分别独立使用。

**1. 查询一条消息**

```go
var record ChatLog

err := m.conn.FindOne(
	ctx,
	&record,
	bson.M{"_id": id},
)
```

结果写入 `record`。没有匹配记录时，返回 `mon.ErrNotFound`。

**2. 插入一条消息**

```go
record := &ChatLog{
	ID:             bson.NewObjectID(),
	ConversationID: "17_18",
	FromUserID:     17,
	ToUserID:       18,
	Content:        "你好",
	SentAt:         time.Now().Unix(),
}

result, err := m.conn.InsertOne(ctx, record)
```

`result.InsertedID` 表示插入文档的 ID，需先确认 `err == nil` 再访问。

**3. 修改指定字段**

```go
result, err := m.conn.UpdateOne(
	ctx,
	bson.M{"_id": id},                 // 找哪条消息。
	bson.M{"$set": bson.M{             // 修改哪些字段。
		"content":  "修改后的内容",
		"updateAt": time.Now(),
	}},
)
```

成功后可检查：

```go
result.MatchedCount  // 匹配了多少条。
result.ModifiedCount // 实际修改了多少条。
```

根据 `_id` 修改，也可以简写为：

```go
result, err := m.conn.UpdateByID(
	ctx,
	id,
	bson.M{"$set": bson.M{"content": "修改后的内容"}},
)
```

**4. 删除一条消息**

```go
deletedCount, err := m.conn.DeleteOne(
	ctx,
	bson.M{"_id": id},
)
```

没有匹配消息时，通常返回 `deletedCount == 0`，不是“记录不存在”错误。

**5. 统计会话消息数量**

```go
total, err := m.conn.CountDocuments(
	ctx,
	bson.M{"conversationId": "17_18"},
)
```

**6. 修改并获取修改后的消息**

```go
var record ChatLog

err := m.conn.FindOneAndUpdate(
	ctx,
	&record,
	bson.M{"_id": id},
	bson.M{"$set": bson.M{"content": "修改后的内容"}},
	options.FindOneAndUpdate().
		SetReturnDocument(options.After),
)
```

`options.After` 表示读取修改后的文档；默认读取修改前的文档。

你当前先掌握 **`InsertOne`、`FindOne`、`Find`、`UpdateOne`、`DeleteOne`、`CountDocuments`**，就能覆盖消息存储的大部分基础操作。


**当前使用的 `m.conn` 方法里，基本可以这样记。** 不过这里应叫“接收结果的参数”，不是 Go 的“方法接收者”。

**需要把查询结果写入变量的方法，通常第三个参数是条件：**

```
m.conn.Find(ctx, &list, filter, opts...)
m.conn.FindOne(ctx, &record, filter, opts...)
m.conn.FindOneAndUpdate(ctx, &record, filter, update, opts...)
```

顺序是：

```
ctx → 接收结果的变量指针 → 查询条件 → 其他参数
```

**不需要传入结果变量的方法，通常第二个参数是条件：**

```
m.conn.UpdateOne(ctx, filter, update, opts...)
m.conn.DeleteOne(ctx, filter, opts...)
m.conn.CountDocuments(ctx, filter, opts...)
```

但有几个例外：

```
m.conn.InsertOne(ctx, document)      // 第二个参数是新增数据。
m.conn.UpdateByID(ctx, id, update)   // 第二个参数是 ID。
m.conn.Aggregate(ctx, &list, pipeline) // 第三个参数是聚合管道。
```

所以这个规律可以辅助记忆，**具体仍以方法签名为准，而且它针对的是 go-zero 的 `mon.Model` 封装。**

22:42