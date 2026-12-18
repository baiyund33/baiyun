package model

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/mon"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ ChatLogModel = (*customChatLogModel)(nil)

type (
	// ChatLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customChatLogModel.
	ChatLogModel interface {
		chatLogModel

		ListByConversation(
			ctx context.Context, conversationID, beforeID string, limit int64) ([]*ChatLog, error)

		ListRecentConversations(
			ctx context.Context, userID int64, beforeID string, limit int64) ([]*ChatLog, error)

		MarkRead(
			ctx context.Context, userID, friendID int64, ids []bson.ObjectID) (int64, error)

		ListByIDs(
			ctx context.Context, ids []bson.ObjectID) ([]*ChatLog, error)

		CountUnreadByConversations(
			ctx context.Context, userID int64, conversationIDs []string) (map[string]int64, error)

		// 返回true表示新插入，false表示相同消息此前已保存。
		InsertIfAbsent(ctx context.Context, data *ChatLog) (bool, error)
		InsertBatchIfAbsent(ctx context.Context, records []*ChatLog) error
	}

	customChatLogModel struct {
		*defaultChatLogModel
	}
)

// NewChatLogModel returns a model for the mongo.
func NewChatLogModel(
	url, db, collection string,
	opts ...mon.Option,
) ChatLogModel {
	conn := mon.MustNewModel(url, db, collection, opts...)

	return &customChatLogModel{
		defaultChatLogModel: newDefaultChatLogModel(conn),
	}
}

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
		// 将24位十六进制字符串转换为 bson.ObjectID
		// bson.ObjectID是一个长度为12的字节数组，
		id, err := bson.ObjectIDFromHex(beforeID)
		if err != nil {
			return nil, ErrInvalidObjectId
		}
		filter["_id"] = bson.M{"$lt": id} // 小于
	}

	list := make([]*ChatLog, 0)
	// 按条件查询 MongoDB 中的多条文档，并把结果填入你传入的切片。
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

// ListRecentConversations 查询当前用户各个会话的最新消息。
func (m *customChatLogModel) ListRecentConversations(
	ctx context.Context,
	userID int64,
	beforeID string,
	limit int64,
) ([]*ChatLog, error) {
	if userID <= 0 {
		return nil, errors.New("用户ID必须大于0")
	}
	// RPC每页最多50条，允许多查1条判断是否还有下一页。
	if limit < 1 || limit > 51 {
		return nil, errors.New("查询数量必须为1至51")
	}

	// []bson.M	按顺序排列的一组处理步骤
	pipeline := []bson.M{
		// 只查询当前用户发送或接收的消息。
		{
			// $match 筛选满足条件的数据，类似SQL的 WHERE
			"$match": bson.M{
				// 群聊单独查询，不能混入双人会话列表。
				"$nor": bson.A{bson.M{"groupId": bson.M{"$gt": 0}}},
				// $or	两个条件满足任意一个即可
				"$or": bson.A{
					bson.M{"fromUserId": userID},
					bson.M{"toUserId": userID},
				},
			},
		},

		// 先把新消息排在前面。
		{"$sort": bson.M{"_id": -1}},

		// 同一会话分为一组，每组保留第一条完整消息。
		{
			// _id 在 $group 阶段是固定写法，表示“按什么来分”。
			// "$conversationId" 前面的 $ 表示引用文档里的字段值。
			"$group": bson.M{
				"_id": "$conversationId",
				// 分完组之后，每一组里可能有几十条聊天记录，我们只需要保留最新的一条并放到名为 latest 的字段中：
				// $first：取这个组里的第一条数据。
				// $$ROOT：MongoDB 内置的系统变量，代表当前这条完整的文档本身（包含它的所有字段：id、内容、发送人、时间戳等），而不是某个单一字段。
				"latest": bson.M{"$first": "$$ROOT"},
			},
		},

		// 将分组中的消息恢复为普通ChatLog文档。
		// $replaceRoot（替换根文档）：告诉 MongoDB，把当前数据最外层的“外壳”扔掉，用指定的内部字段作为新的顶层根对象。
		// "newRoot": "$latest"：把刚才存放在 latest 字段里的整条完整消息，提拔为顶层数据。
		{
			"$replaceRoot": bson.M{
				"newRoot": "$latest",
			},
		},
	}

	// 对每个会话的最新消息进行分页过滤。
	if beforeID != "" {
		// 1. 把前端传来的 24 位 16 进制字符串转成 MongoDB 原生的 ObjectID 对象
		id, err := bson.ObjectIDFromHex(beforeID)
		if err != nil {
			return nil, ErrInvalidObjectId
		}
		// 2. 向管道追加过滤条件：只查比这个 ID 更早的数据
		pipeline = append(pipeline, bson.M{
			"$match": bson.M{
				"_id": bson.M{"$lt": id},
			},
		})
	}

	// 分组不保证顺序，因此重新排序后再限制数量。
	pipeline = append(
		pipeline,
		bson.M{"$sort": bson.M{"_id": -1}},
		bson.M{"$limit": limit},
	)

	list := make([]*ChatLog, 0)
	if err := m.conn.Aggregate(ctx, &list, pipeline); err != nil {
		return nil, err
	}

	return list, nil
}

// MarkRead 只标记指定聊天对象发给当前用户、且尚未读的消息。
func (m *customChatLogModel) MarkRead(
	ctx context.Context,
	userID, friendID int64,
	ids []bson.ObjectID,
) (int64, error) {
	if userID <= 0 || friendID <= 0 || userID == friendID {
		return 0, errors.New("聊天双方ID无效")
	}
	if len(ids) == 0 || len(ids) > 100 {
		return 0, errors.New("消息ID数量必须为1至100")
	}
	for _, id := range ids {
		if id.IsZero() {
			return 0, ErrInvalidObjectId
		}
	}

	filter := bson.M{
		"_id":        bson.M{"$in": ids},
		"toUserId":   userID,
		"fromUserId": friendID,
		"$or": bson.A{
			bson.M{"readAt": 0},
			bson.M{"readAt": bson.M{"$exists": false}},
		},
	}

	now := time.Now()
	update := bson.M{
		"$set": bson.M{
			"readAt":   now.Unix(),
			"updateAt": now,
		},
	}

	result, err := m.conn.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, err
	}

	return result.ModifiedCount, nil
}

// ListByIDs 批量读取指定消息，供业务层校验消息是否存在及其归属。
func (m *customChatLogModel) ListByIDs(
	ctx context.Context,
	ids []bson.ObjectID,
) ([]*ChatLog, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, errors.New("消息ID数量必须为1至100")
	}
	for _, id := range ids {
		if id.IsZero() {
			return nil, ErrInvalidObjectId
		}
	}

	filter := bson.M{
		"_id": bson.M{"$in": ids},
	}

	list := make([]*ChatLog, 0)
	if err := m.conn.Find(ctx, &list, filter); err != nil {
		return nil, err
	}

	return list, nil
}

// CountUnreadByConversations 一次统计当前用户在指定会话中的未读数量。
func (m *customChatLogModel) CountUnreadByConversations(
	ctx context.Context,
	userID int64,
	conversationIDs []string,
) (map[string]int64, error) {
	if userID <= 0 {
		return nil, errors.New("用户ID必须大于0")
	}
	if len(conversationIDs) > 50 {
		return nil, errors.New("每次最多统计50个会话")
	}

	counts := make(map[string]int64, len(conversationIDs))
	if len(conversationIDs) == 0 {
		return counts, nil
	}
	for _, id := range conversationIDs {
		if id == "" {
			return nil, errors.New("会话ID不能为空")
		}
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{
				"toUserId": userID,
				"conversationId": bson.M{
					"$in": conversationIDs,
				},
				"$or": bson.A{
					bson.M{"readAt": 0},
					bson.M{"readAt": bson.M{"$exists": false}},
				},
			},
		},
		{
			"$group": bson.M{
				"_id":   "$conversationId",
				"count": bson.M{"$sum": 1},
			},
		},
	}

	var rows []struct {
		ConversationID string `bson:"_id"`
		Count          int64  `bson:"count"`
	}
	if err := m.conn.Aggregate(ctx, &rows, pipeline); err != nil {
		return nil, err
	}

	for _, row := range rows {
		counts[row.ConversationID] = row.Count
	}
	return counts, nil
}

func (m *customChatLogModel) InsertIfAbsent(ctx context.Context, data *ChatLog) (bool, error) {
	// Kafka事件必须提前提供稳定ID，不能在消费时重新生成。
	if data == nil || data.ID.IsZero() {
		return false, errors.New("消息及消息ID不能为空")
	}

	// 使用副本准备首次插入，不提前修改调用方的数据。
	// 使用：取得这个指针指向的那个ChatLog值
	record := *data
	now := time.Now()
	record.CreateAt = now
	record.UpdateAt = now

	result, err := m.conn.InsertOne(ctx, &record)
	if err == nil {
		if result == nil || !result.Acknowledged {
			return false, errors.New("消息写入未获得数据库确认")
		}
		*data = record
		return true, nil
	}

	// 普通数据库错误不能当成重复消费成功。
	if !mongo.IsDuplicateKeyError(err) {
		return false, err
	}

	// 重复键可能来自重放，也可能是ID冲突，需要读取核对。
	existing, err := m.FindOne(ctx, record.ID.Hex())
	if err != nil {
		return false, err
	}

	if existing.ConversationID != record.ConversationID ||
		existing.GroupID != record.GroupID ||
		existing.FromUserID != record.FromUserID ||
		existing.ToUserID != record.ToUserID ||
		existing.Content != record.Content ||
		existing.SentAt != record.SentAt {
		return false, errors.New("消息ID已存在，但消息内容不一致")
	}

	// 同一消息已保存：保留原来的已读状态及创建、更新时间。
	*data = *existing
	return false, nil
}
