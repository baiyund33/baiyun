MongoDB 常见操作包括 **CRUD（增删改查）、条件筛选、排序分页、统计聚合、索引和事务**。下面用 `mongosh`（MongoDB 命令行工具）演示。

先对应一下你熟悉的 MySQL 概念：

|MySQL|MongoDB|含义|
|---|---|---|
|数据库|database|一组业务数据|
|表|collection（集合）|一组文档|
|行|document（文档）|一条数据，支持嵌套对象和数组|
|列|field（字段）|文档中的属性|
|主键|`_id`|文档唯一标识，通常自动生成 ObjectId|

示例使用学习数据库：

```
use baiyun_demo
```

**1. 新增：`insertOne` / `insertMany`**

```
// 插入一个用户。
db.users.insertOne({
  user_id: 1001,
  name: "小白",
  age: 20,
  tags: ["Go", "MongoDB"],
  profile: { city: "杭州" },
  created_at: new Date()
})

// 批量插入。
db.users.insertMany([
  { user_id: 1002, name: "小云", age: 22 },
  { user_id: 1003, name: "小明", age: 25 }
])
```

**2. 查询：`findOne` / `find`**

```
// 查询一条；没有匹配文档时返回 null。
db.users.findOne({ user_id: 1001 })

// 查询多条；返回游标，可以继续排序、限制数量。
db.users.find({ age: { $gte: 20 } })

// 查询指定字段：1 表示包含，0 表示排除 _id。
db.users.find(
  { age: { $gte: 20 } },
  { name: 1, age: 1, _id: 0 }
)

// 查询嵌套字段。
db.users.find({ "profile.city": "杭州" })

// 查询 tags 数组中包含 "Go" 的文档。
db.users.find({ tags: "Go" })
```

包含字段和排除字段通常不能混用，`_id` 是例外。

常用查询条件：

|操作符|含义|示例|
|---|---|---|
|$gt / $gte|大于 / 大于等于|`{ age: { $gte: 18 } }`|
|$lt / $lte|小于 / 小于等于|`{ age: { $lt: 30 } }`|
|$ne|不等于|`{ status: { $ne: 0 } }`|
|$in|属于指定值中的一个|`{ user_id: { $in: [1001, 1002] } }`|
|$exists|字段是否存在|`{ phone: { $exists: true } }`|
|$or|多个条件任意满足|`{ $or: [{ age: 20 }, { name: "小云" }] }`|

同一个筛选对象中的多个条件默认是“并且”：

```
// 年龄在 [18, 30) 之间，并且位于杭州。
db.users.find({
  age: { $gte: 18, $lt: 30 },
  "profile.city": "杭州"
})
```

**3. 修改：`updateOne` / `updateMany`**

```
// 修改一个用户的名字，其他字段保留。
db.users.updateOne(
  { user_id: 1001 },
  { $set: { name: "白云" } }
)

// 修改所有符合条件的用户。
db.users.updateMany(
  { age: { $lt: 18 } },
  { $set: { status: "minor" } }
)

// 没找到就新增，找到就修改。
db.users.updateOne(
  { user_id: 1004 },
  { $set: { name: "新用户", age: 18 } },
  { upsert: true }
)
```

更新结果中的 `matchedCount` 表示匹配数量，`modifiedCount` 表示实际修改数量。匹配到了，但新旧值一样，修改数量也可能是 0。

常用修改操作符：

|操作符|作用|
|---|---|
|$set|设置字段|
|$unset|删除字段|
|$inc|数值增加或减少|
|$push|向数组追加元素，允许重复|
|$addToSet|向数组追加尚不存在的元素|
|$pull|删除数组中符合条件的元素|
|$setOnInsert|upsert 新增文档时才设置字段|

```
db.users.updateOne(
  { user_id: 1001 },
  {
    $inc: { age: 1 },
    $addToSet: { tags: "Redis" },
    $unset: { temporary_field: "" }
  }
)
```

这些操作符用于精确修改指定字段或数组元素。[官方更新操作符说明](https://www.mongodb.com/docs/manual/reference/mql/update/)

另外，`replaceOne()` 是**替换整份文档**，未包含的旧字段会被移除，`_id` 保持不变；普通字段修改优先使用 $set。

**4. 删除：`deleteOne` / `deleteMany`**

```
// 删除一个指定用户。
db.users.deleteOne({ user_id: 1004 })

// 删除所有符合条件的用户。
db.users.deleteMany({ status: "disabled" })
```

`deleteMany({})` 会删除集合中全部文档，因此筛选条件要核对清楚。上述增删改查均使用 MongoDB 的文档筛选方式。[官方 CRUD 说明](https://www.mongodb.com/docs/manual/crud/)

**5. 排序、分页、计数**

```
// 1 升序，-1 降序；_id 用来稳定相同年龄的排序。
db.users.find()
  .sort({ age: -1, _id: -1 })
  .skip(20)
  .limit(10)

// 精确统计符合条件的数量。
db.users.countDocuments({ age: { $gte: 18 } })

// 获取不重复的年龄。
db.users.distinct("age")
```

分页通常是：

```
skip = (页码 - 1) × 每页数量
```

数据量大、翻页很深时，更适合根据上一页最后一条记录的位置查询，避免很大的 `skip`。

**6. 聚合：`aggregate`**

聚合管道可以理解为“数据依次经过筛选、分组、统计、排序”。例如统计每个发送者的消息数量：

```
db.messages.aggregate([
  { $match: { conversation_id: "chat_1001_1002" } },
  { $group: { _id: "$sender_id", count: { $sum: 1 } } },
  { $sort: { count: -1 } }
])
```

$match 筛选，$group 分组，$sum 统计，$sort 排序。[官方聚合说明](https://www.mongodb.com/docs/manual/aggregation/)

**7. 索引**

索引帮助数据库快速找到数据，也可以约束唯一性：

```
// 用户编号不能重复。
db.users.createIndex(
  { user_id: 1 },
  { unique: true }
)

// 支持按会话查询消息，并按时间和 _id 倒序排列。
db.messages.createIndex({
  conversation_id: 1,
  created_at: -1,
  _id: -1
})

// 查看索引。
db.messages.getIndexes()

// 查看查询执行情况。
db.messages.find({ conversation_id: "chat_1001_1002" })
  .sort({ created_at: -1, _id: -1 })
  .limit(20)
  .explain("executionStats")
```

索引应围绕实际查询设计；增加索引也会增加存储和写入开销。[官方索引说明](https://www.mongodb.com/docs/manual/indexes/)

**8. 事务与原子性**

MongoDB 对**单个文档的写入是原子的**，即一次修改整体成功或失败。但 `updateMany()` 涉及多个文档时，并不自动保证全部一起成功。

需要多个文档一起提交或回滚时，使用事务；多文档事务要求副本集或分片集群，普通 standalone 单机模式不支持。[官方事务说明](https://www.mongodb.com/docs/manual/core/transactions/)

对于你的 IM 学习项目，可以先掌握：**插入消息 → 按会话查询 → 排序分页 → 更新消息状态 → 为查询建立索引**。这些示例只演示 MongoDB 用法，尚未接入或操作项目数据库。