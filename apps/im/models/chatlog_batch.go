package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// InsertBatchIfAbsent只在整批确认后返回成功，不用覆盖更新掩盖ID冲突。
// ordered写入中断时可能已有前缀落库；调用者不能据此提交整批消费位置。
func (m *customChatLogModel) InsertBatchIfAbsent(ctx context.Context, records []*ChatLog) error {
	return insertChatBatch(ctx, records,
		func(ctx context.Context, docs []any) (*mongo.InsertManyResult, error) {
			return m.conn.InsertMany(ctx, docs, options.InsertMany().SetOrdered(true))
		}, m.InsertIfAbsent)
}

func insertChatBatch(ctx context.Context, records []*ChatLog,
	insert func(context.Context, []any) (*mongo.InsertManyResult, error),
	reconcile func(context.Context, *ChatLog) (bool, error),
) error {
	if len(records) == 0 || len(records) > 1000 {
		return errors.New("批量消息数量必须为1至1000")
	}
	docs := make([]any, len(records))
	now := time.Now()
	for i, record := range records {
		if record == nil || record.ID.IsZero() {
			return errors.New("批量消息及消息ID不能为空")
		}
		copy := *record
		copy.CreateAt, copy.UpdateAt = now, now
		docs[i] = &copy
	}
	result, err := insert(ctx, docs)
	if err == nil {
		if result == nil || !result.Acknowledged || len(result.InsertedIDs) != len(records) {
			return errors.New("批量消息写入未获得完整数据库确认")
		}
		for i := range records {
			*records[i] = *docs[i].(*ChatLog)
		}
		return nil
	}
	// 只允许纯重复键错误进入幂等核对；写关注失败/网络未知不能当成功。
	var bulk mongo.BulkWriteException
	if !errors.As(err, &bulk) || bulk.WriteConcernError != nil || len(bulk.WriteErrors) == 0 {
		return err
	}
	for _, failure := range bulk.WriteErrors {
		if failure.Code != 11000 {
			return err
		}
	}
	// 重放是异常路径：逐条复用现有内容核对并补写后缀。
	// 保留已有记录的时间和已读状态；发现同ID不同内容即停止。
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := reconcile(ctx, record); err != nil {
			return fmt.Errorf("核对批量重放消息%d失败: %w", i, err)
		}
	}
	return nil
}
