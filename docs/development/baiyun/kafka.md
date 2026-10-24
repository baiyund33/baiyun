#### 1.WS服务增加**可选Kafka配置**
在 [config.go](E:/code/baiyun/apps/im/ws/internal/config/config.go) 的`Config`结构体中增加：

```
Kafka KafkaConfig `json:",optional"`
```

在该文件末尾增加：

```
type KafkaConfig struct {
	Enabled bool `json:",default=false"`

	Brokers []string `json:",optional"`
	Topic   string   `json:",optional"`
	GroupID string   `json:",optional"`

	// 等待Kafka确认写入的时间，不代表消息已保存到MongoDB。
	PublishTimeoutMs int `json:",default=3000"`
}
```

在 [im.example.yaml](E:/code/baiyun/apps/im/ws/etc/im.example.yaml) 以及服务器的`/data/baiyun/apps/im/ws/etc/im.yaml`末尾追加，保留原配置：

```
Kafka:
  Enabled: false
  Brokers:
    - kafka:9092
  Topic: baiyun.im.messages.v1
  GroupID: baiyun-im-message-writer-v1
  PublishTimeoutMs: 3000
```

在本地项目根目录执行：

```
gofmt -w apps/im/ws/internal/config/config.go
go test ./apps/im/ws/internal/config
```

**这一步只准备配置，不需要重建服务器服务，也不要改成`Enabled: true`**

#### 2.创建共享生产者，并在服务退出时关闭它。
你已加好`KafkaConfig`，可以继续。

1. 在项目根目录安装客户端：

```
go get github.com/segmentio/kafka-go@v0.4.51
```

2. 新建文件`E:\code\baiyun\apps\im\ws\internal\mq\producer.go`：

```go
package mq

import (
	"errors"
	"strings"
	"time"

	"baiyun/apps/im/ws/internal/config"

	"github.com/segmentio/kafka-go"
)

type Producer struct {
	writer  *kafka.Writer
	timeout time.Duration
}

func NewProducer(c config.KafkaConfig) (*Producer, error) {
	// 未启用时不创建客户端，保持原同步模式。
	if !c.Enabled {
		return nil, nil
	}

	if len(c.Brokers) == 0 {
		return nil, errors.New("启用Kafka时必须配置Brokers")
	}
	for _, addr := range c.Brokers {
		if strings.TrimSpace(addr) == "" {
			return nil, errors.New("Kafka Broker地址不能为空")
		}
	}
	if strings.TrimSpace(c.Topic) == "" {
		return nil, errors.New("启用Kafka时必须配置Topic")
	}
	if c.PublishTimeoutMs <= 0 {
		return nil, errors.New("Kafka发布超时必须大于0")
	}

	return &Producer{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(c.Brokers...),
			Topic:                  c.Topic,
			Balancer:               &kafka.Hash{},
			RequiredAcks:           kafka.RequireAll,
			Async:                  false,
			BatchTimeout:           5 * time.Millisecond,
			AllowAutoTopicCreation: false,
		},
		timeout: time.Duration(c.PublishTimeoutMs) * time.Millisecond,
	}, nil
}

func (p *Producer) Close() error {
	if p == nil {
		return nil
	}
	return p.writer.Close()
}
```

这里先理解四个设置：

|设置|作用|
|---|---|
|`Hash`|后续根据消息Key选择分区，我们将使用会话ID|
|`RequireAll`|等待当前ISR中的副本确认；你只有一个副本，仍只有一份数据|
|`Async: false`|后续发送调用等待结果，不是放进客户端内存就返回成功|
|`AllowAutoTopicCreation: false`|主题必须预先创建，避免名称写错时自动创建新主题|

这些是客户端的写入控制选项。[官方API说明](https://pkg.go.dev/github.com/segmentio/kafka-go@v0.4.51#Writer)

3. 修改[servicecontext.go](E:/code/baiyun/apps/im/ws/internal/svc/servicecontext.go)。

在`import`中增加：

```go
chatmq "baiyun/apps/im/ws/internal/mq"
```

在`ServiceContext`中增加：

```go
ChatProducer *chatmq.Producer
```

在`NewServiceContext`的`return &ServiceContext{...}`之前增加：

```go
producer, err := chatmq.NewProducer(c.Kafka)
if err != nil {
	panic(err)
}
```

在返回的结构体中增加：

```
ChatProducer: producer,
```

生产者和RPC客户端、数据库Model一样，**在服务初始化时创建一次，后续请求共享**，不能每条消息都创建。

4. 修改[im.go](E:/code/baiyun/apps/im/ws/im.go)，在这一行之后：

```
ctx := svc.NewServiceContext(c)
```

增加：

```
defer ctx.ChatProducer.Close()
```

5. 在项目根目录格式化、验证：

```
gofmt -w apps/im/ws/internal/mq
gofmt -w apps/im/ws/internal/svc/servicecontext.go apps/im/ws/im.go

go test ./apps/im/ws/...
```

**保持`Enabled: false`，本步不需要上传部署。**

#### 3.把一条聊天消息编码成JSON，按会话分区，并带超时写入Kafka
先记住：**消息ID在构造事件时生成一次，不能在每次发送或重试时重新生成。**

1. 新建`E:\code\baiyun\apps\im\ws\internal\mq\event.go`：

```go
package mq

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ChatEvent 是生产者和消费者共同遵守的消息格式。
type ChatEvent struct {
	Version        int    `json:"version"`
	ID             string `json:"id"`
	ConversationID string `json:"conversationId"`
	FromUserID     int64  `json:"fromUserId"`
	ToUserID       int64  `json:"toUserId"`
	Content        string `json:"content"`
	SentAt         int64  `json:"sentAt"`
}

func conversationID(a, b int64) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d_%d", a, b)
}

func NewChatEvent(fromID, toID int64, content string) (ChatEvent, error) {
	event := ChatEvent{
		Version:        1,
		ID:             bson.NewObjectID().Hex(),
		ConversationID: conversationID(fromID, toID),
		FromUserID:     fromID,
		ToUserID:       toID,
		Content:        content,
		SentAt:         time.Now().Unix(),
	}
	return event, event.Validate()
}

func (e ChatEvent) Validate() error {
	if e.Version != 1 {
		return errors.New("不支持的消息事件版本")
	}
	id, err := bson.ObjectIDFromHex(e.ID)
	if err != nil || id == bson.NilObjectID {
		return errors.New("消息ID无效")
	}
	if e.FromUserID <= 0 || e.ToUserID <= 0 ||
		e.FromUserID == e.ToUserID {
		return errors.New("消息双方用户ID无效")
	}
	if e.ConversationID != conversationID(e.FromUserID, e.ToUserID) {
		return errors.New("会话ID与消息双方不匹配")
	}
	if !utf8.ValidString(e.Content) ||
		strings.TrimSpace(e.Content) == "" ||
		utf8.RuneCountInString(e.Content) > 1000 {
		return errors.New("消息正文必须为1到1000个有效字符")
	}
	if e.SentAt <= 0 {
		return errors.New("消息时间无效")
	}
	return nil
}
```

其中：

- `ID`：后续消费者用同一个ID保存MongoDB，为幂等处理提供基础。
- `ConversationID`：双方共用，例如`16_17`，将作为Kafka消息Key。
- `Version`：将来调整事件结构时，消费者可以识别格式版本。
- `Validate()`：生产、消费两端都能复用的格式校验，**不代替好友权限校验**。

2. 在[producer.go](E:/code/baiyun/apps/im/ws/internal/mq/producer.go)的`import`中补充：

```go
"context"
"encoding/json"
"fmt"
```

然后增加：

```go
func (p *Producer) Publish(ctx context.Context, event ChatEvent) error {
	if p == nil || p.writer == nil {
		return errors.New("Kafka生产者未启用")
	}
	if err := event.Validate(); err != nil {
		return err
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("编码聊天事件失败: %w", err)
	}

	publishCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	err = p.writer.WriteMessages(publishCtx, kafka.Message{
		Key:   []byte(event.ConversationID),
		Value: body,
		Time:  time.Unix(event.SentAt, 0),
	})
	if err != nil {
		return fmt.Errorf("Kafka发布未获得成功确认: %w", err)
	}
	return nil
}
```

**Key负责选分区，Value才是消息内容。** 分区数和Hash算法不变时，相同会话Key会进入同一分区；完整的业务顺序仍需要后续消费逻辑配合。

另外，超时表示“没有取得成功确认”，**不保证Kafka一定没收到**。后续重试要复用事件ID，消费者必须防止重复保存。

3. 新建`apps/im/ws/internal/mq/event_test.go`，先验证事件规则，不连接Kafka：

```go
package mq

import "testing"

func TestChatEvent(t *testing.T) {
	a, err := NewChatEvent(16, 17, "你好")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewChatEvent(17, 16, "收到")
	if err != nil {
		t.Fatal(err)
	}
	if a.ConversationID != b.ConversationID {
		t.Fatal("双方应共用会话ID")
	}
	if a.ID == b.ID {
		t.Fatal("两条不同消息不应共用消息ID")
	}

	a.ConversationID = "错误会话"
	if a.Validate() == nil {
		t.Fatal("应拒绝会话ID不匹配")
	}
	if _, err := NewChatEvent(16, 16, "你好"); err == nil {
		t.Fatal("应拒绝给自己发送")
	}
}
```

最后在项目根目录执行：

```
gofmt -w apps/im/ws/internal/mq
go test ./apps/im/ws/...
```

**继续保持`Enabled: false`，也先不要修改`SendChatMessage`**

#### 4.实现**幂等保存**：同一消息重复消费时，数据库只保留一条记录。

只修改[chatlogmodel.go](E:/code/baiyun/apps/im/models/chatlogmodel.go)，**不要修改`chatlogmodelgen.go`生成文件**。

1. 在`ChatLogModel`接口内增加：

```go
// 返回true表示新插入，false表示相同消息此前已保存。
InsertIfAbsent(ctx context.Context, data *ChatLog) (bool, error)
```

2. 在现有`import`中补充：

```go
"go.mongodb.org/mongo-driver/v2/mongo"
```

`context`、`errors`、`time`已经存在，不要重复添加。

3. 在文件末尾增加：

```go
func (m *customChatLogModel) InsertIfAbsent(
	ctx context.Context,
	data *ChatLog,
) (bool, error) {
	// Kafka事件必须提前提供稳定ID，不能在消费时重新生成。
	if data == nil || data.ID.IsZero() {
		return false, errors.New("消息及消息ID不能为空")
	}

	// 使用副本准备首次插入，不提前修改调用方的数据。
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
```

这个方法处理三种情况：

|情况|返回值|
|---|---|
|第一次保存成功|`true, nil`|
|相同ID、相同消息已保存|`false, nil`|
|数据库失败或相同ID对应不同消息|`false, error`|

它直接利用MongoDB的`_id`唯一约束，**先插入，遇到重复再核对**，正常路径不需要额外查询。

注意：`false, nil`只表示“此前已保存”，**不能因此直接跳过后续推送**。消费者可能上次保存成功后、推送之前退出，后续消费逻辑必须处理这个窗口。

修改后，在项目根目录执行：

```
gofmt -w apps/im/models/chatlogmodel.go
go test ./apps/im/...
```

这能检查编译及已有测试，但还不等于验证真实MongoDB的重复消费行为。

#### 5.实现**消费者读取 Kafka → 幂等保存 MongoDB → 保存成功后提交消费位置**。

先完成消费者本身，保持 `Kafka.Enabled: false`，暂时不接入正式消息链路。

在 apps/im/ws/internal/mq/consumer.go 新建：

```go
package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/config"

	"github.com/segmentio/kafka-go"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 只声明消费者实际需要的数据访问方法。
type chatStore interface {
	InsertIfAbsent(context.Context, *immodels.ChatLog) (bool, error)
}

type Consumer struct {
	reader *kafka.Reader
	store  chatStore
}

func NewConsumer(c config.KafkaConfig, store chatStore) (*Consumer, error) {
	if !c.Enabled {
		return nil, nil
	}

	if len(c.Brokers) == 0 {
		return nil, errors.New("Kafka Brokers不能为空")
	}
	for _, broker := range c.Brokers {
		if strings.TrimSpace(broker) == "" {
			return nil, errors.New("Kafka Broker地址不能为空")
		}
	}
	if strings.TrimSpace(c.Topic) == "" {
		return nil, errors.New("Kafka Topic不能为空")
	}
	if strings.TrimSpace(c.GroupID) == "" {
		return nil, errors.New("Kafka GroupID不能为空")
	}
	if store == nil {
		return nil, errors.New("聊天记录模型不能为空")
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: c.Brokers,
		Topic:   c.Topic,
		GroupID: c.GroupID,

		MinBytes: 1,
		MaxBytes: 1 << 20,

		// 0表示同步提交，CommitMessages返回后才知道提交结果。
		CommitInterval: 0,

		// 仅在消费组尚无已提交位置时，从最早的消息开始。
		StartOffset: kafka.FirstOffset,
	})

	return &Consumer{
		reader: reader,
		store:  store,
	}, nil
}

func (c *Consumer) Run(ctx context.Context) error {
	if c == nil || c.reader == nil {
		return errors.New("Kafka消费者未启用")
	}

	for {
		// FetchMessage读取消息，但不会自动提交消费位置。
		message, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("读取Kafka消息失败: %w", err)
		}

		saveCtx, cancelSave := context.WithTimeout(ctx, 5*time.Second)
		err = c.saveMessage(saveCtx, message)
		cancelSave()

		if err != nil {
			// 当前消息未保存成功，停止处理，不能跳过后继续提交。
			return fmt.Errorf(
				"处理Kafka消息失败，partition=%d offset=%d: %w",
				message.Partition, message.Offset, err,
			)
		}

		commitCtx, cancelCommit := context.WithTimeout(ctx, 5*time.Second)
		err = c.reader.CommitMessages(commitCtx, message)
		cancelCommit()

		if err != nil {
			return fmt.Errorf(
				"提交Kafka消费位置失败，partition=%d offset=%d: %w",
				message.Partition, message.Offset, err,
			)
		}
	}
}

func (c *Consumer) saveMessage(ctx context.Context, message kafka.Message) error {
	var event ChatEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("解析聊天事件失败: %w", err)
	}

	if err := event.Validate(); err != nil {
		return fmt.Errorf("聊天事件校验失败: %w", err)
	}

	if string(message.Key) != event.ConversationID {
		return errors.New("Kafka Key与会话ID不一致")
	}

	id, err := bson.ObjectIDFromHex(event.ID)
	if err != nil {
		return fmt.Errorf("解析消息ID失败: %w", err)
	}

	record := &immodels.ChatLog{
		ID:             id,
		ConversationID: event.ConversationID,
		FromUserID:     event.FromUserID,
		ToUserID:       event.ToUserID,
		Content:        event.Content,
		SentAt:         event.SentAt,
	}

	// 使用事件原有ID；重复消费不会再次插入同一条聊天记录。
	if _, err := c.store.InsertIfAbsent(ctx, record); err != nil {
		return fmt.Errorf("保存聊天记录失败: %w", err)
	}

	return nil
}

func (c *Consumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
```

这里重点理解三个地方：

- **`FetchMessage`**：先取消息，不自动提交，保存成功后由我们调用 `CommitMessages`。
- **幂等保存**：假设 MongoDB 保存成功，但提交位置失败，重启后会再次收到消息；沿用原来的消息 ID，可以避免重复插入。
- **失败立即退出**：提交同一分区的较大 offset，会覆盖前面的位置。因此不能忽略保存错误后继续消费、提交后面的消息。

在项目根目录执行：

```
gofmt -w apps/im/ws/internal/mq/consumer.go
go test ./apps/im/...
```

这一版先用单循环处理，便于理解保存和提交的关系

#### 6.保存成功后，向接收人的在线连接推送消息，然后提交消费位置。
**1. 为消费者增加连接管理器**

修改 [consumer.go](E:/code/baiyun/apps/im/ws/internal/mq/consumer.go)，增加导入：

```go
"baiyun/apps/im/ws/internal/connection"
```

结构体改为：

```go
type Consumer struct {
	reader      *kafka.Reader
	store       chatStore
	connections *connection.Manager
}
```

构造函数增加参数：

```go
func NewConsumer(
	c config.KafkaConfig,
	store chatStore,
	connections *connection.Manager,
) (*Consumer, error) {
```

在已有的 `store == nil` 检查之后增加：

```go
if connections == nil {
	return nil, errors.New("在线连接管理器不能为空")
}
```

最后的返回改为：

```go
return &Consumer{
	reader:      reader,
	store:       store,
	connections: connections,
}, nil
```

后续初始化时，要传入 **ServiceContext 中现有的 `Connections`**，这样消费者才能找到 handler 登记的在线用户；不能单独新建一个连接管理器。

**2. 新增推送方法**

新建 delivery.go：

```go
package mq

import (
	"context"
	"encoding/json"
	"fmt"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/types"

	"github.com/gorilla/websocket"
)

func (c *Consumer) forwardMessage(
	ctx context.Context,
	record *immodels.ChatLog,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	message := types.ChatMessage{
		ID:         record.ID.Hex(),
		Type:       "chat",
		FromUserID: record.FromUserID,
		ToUserID:   record.ToUserID,
		Content:    record.Content,
		SentAt:     record.SentAt,
	}

	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("编码在线消息失败: %w", err)
	}

	targets := c.connections.Get(record.ToUserID)

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := target.SendContext(
			ctx, websocket.TextMessage, data,
		); err != nil {
			_ = target.Close()

			// 服务关闭或处理超时，停止当前消息处理。
			if ctx.Err() != nil {
				return ctx.Err()
			}

			// 单条连接失效，继续尝试其他连接。
			continue
		}
	}

	return ctx.Err()
}
```

这里沿用当前业务方式：**先保存，在线时尝试推送；用户离线或连接失效时，通过历史记录查询消息。** 不会一直重试推送而堵住整个分区。

`SendContext` 让等待连接写锁、写入网络的时间，也受到传入上下文的限制。

**3. 在保存成功后调用**

在 `consumer.go` 的 `saveMessage()` 末尾，将：

```go
if _, err := c.store.InsertIfAbsent(ctx, record); err != nil {
	return fmt.Errorf("保存聊天记录失败: %w", err)
}

return nil
```

改为：

```go
if _, err := c.store.InsertIfAbsent(ctx, record); err != nil {
	return fmt.Errorf("保存聊天记录失败: %w", err)
}

return c.forwardMessage(ctx, record)
```

即使数据库中已经存在这条消息，也要尝试推送：上一次消费者可能刚保存成功就退出，还没有来得及推送。因此重放可能产生重复通知，后续客户端需要按消息 ID 去重。

目前处理顺序变为：

```
读取 Kafka
    ↓
幂等保存 MongoDB
    ↓
尝试在线推送；离线则保留历史
    ↓
提交消费位置
```

修改后，在项目根目录执行：

```
gofmt -w apps/im/ws/internal/mq
go test ./apps/im/...
```

先不要启动消费者或开启 Kafka。


#### 7.消费者放进 `ServiceContext`，让它使用与 WebSocket handler **相同的数据库模型和在线连接管理器**。
你已经写好 `forwardMessage`，但目前没有调用它。

**1. 补上推送调用**

在 [consumer.go](E:/code/baiyun/apps/im/ws/internal/mq/consumer.go) 的 `saveMessage()` 末尾，将：

```go
return nil
```

改为：

```go
return c.forwardMessage(ctx, record)
```

注意只修改 `saveMessage()` 最后的返回。

**2. 初始化消费者**

在 [servicecontext.go](E:/code/baiyun/apps/im/ws/internal/svc/servicecontext.go) 的结构体中增加：

```go
ChatConsumer *chatmq.Consumer
```

将 `NewServiceContext` 改为：

```go
func NewServiceContext(c config.Config) *ServiceContext {
	producer, err := chatmq.NewProducer(c.Kafka)
	if err != nil {
		panic(err)
	}

	// handler和消费者必须共用这一份连接登记表。
	connections := connection.NewManager()

	chatLogModel := immodels.NewChatLogModel(
		c.Mongo.Url,
		c.Mongo.Db,
		"chat_log",
	)

	consumer, err := chatmq.NewConsumer(
		c.Kafka,
		chatLogModel,
		connections,
	)
	if err != nil {
		_ = producer.Close()
		panic(err)
	}

	return &ServiceContext{
		Config:      c,
		Connections: connections,
		SocialRpc: socialclient.NewSocial(
			zrpc.MustNewClient(c.SocialRpc),
		),
		ChatLogModel: chatLogModel,
		ChatProducer: producer,
		ChatConsumer: consumer,
	}
}
```

这里不能分别创建两个 `connection.NewManager()`，否则 handler 把用户登记在一份表里，消费者却在另一份空表里查找，消息就推送不到。

**3. 登记关闭操作**

在 [im.go](E:/code/baiyun/apps/im/ws/im.go) 中：

```go
ctx := svc.NewServiceContext(c)
defer ctx.ChatProducer.Close()
```

后面增加：

```go
defer ctx.ChatConsumer.Close()
```

开关关闭时，`ChatConsumer` 为 `nil`；你的 `Close()` 已有判空处理，因此可以安全调用。

**4. 格式化并检查**

在项目根目录执行：

```go
gofmt -w apps/im/ws/internal/mq apps/im/ws/internal/svc/servicecontext.go apps/im/ws/im.go
go test ./apps/im/...
```

本步只初始化和登记关闭，**还不调用 `Run()`，保持 `Enabled: false`**


#### 8.封装消费者的**后台运行和退出清理**。
新建 consumer_task.go：
```go
package mq

import (
	"context"
	"errors"
	"sync"
)

type ConsumerTask struct {
	consumer *Consumer
	cancel   context.CancelFunc

	done   chan struct{}
	errors chan error

	stopOnce sync.Once
	closeErr error
}

func StartConsumerTask(
	parent context.Context,
	consumer *Consumer,
) (*ConsumerTask, error) {
	if parent == nil {
		return nil, errors.New("消费者父上下文不能为空")
	}
	if consumer == nil {
		return nil, errors.New("消费者不能为空")
	}

	ctx, cancel := context.WithCancel(parent)

	task := &ConsumerTask{
		consumer: consumer,
		cancel:   cancel,
		done:     make(chan struct{}),
		errors:   make(chan error, 1),
	}

	go func() {
		defer close(task.done)
		defer close(task.errors)

		err := consumer.Run(ctx)

		// 主动停止产生的取消错误，不作为消费故障上报。
		if err != nil && ctx.Err() == nil {
			task.errors <- err
		}
	}()

	return task, nil
}

func (t *ConsumerTask) Errors() <-chan error {
	return t.errors
}

func (t *ConsumerTask) Stop() error {
	if t == nil {
		return nil
	}

	t.stopOnce.Do(func() {
		t.cancel()
		t.closeErr = t.consumer.Close()

		// 等待消费循环退出，再结束清理。
		<-t.done
	})

	return t.closeErr
}
```

这一步涉及三个基础概念：

- **`go func()`**：启动一个 goroutine，也就是并发执行的任务。`Run()` 会持续消费，放到后台后不会挡住入口继续启动 HTTP 服务。
- **channel（通道）**：`errors` 将消费错误交给入口；`done` 在循环退出后关闭，`<-t.done` 用于等待它退出。错误通道容量为 `1`，避免入口尚未读取时，消费者卡在上报错误处。
- **`sync.Once`**：保证停止操作只执行一次，避免多处退出逻辑重复关闭资源。

停止顺序是：

```
cancel：通知处理流程停止
    ↓
Close：关闭 Kafka Reader
    ↓
等待 Run 返回
```

注意，取消时尚未提交的消息，后续可能重新消费，因此仍依赖前面的幂等保存。

保存后执行：

```go
gofmt -w apps/im/ws/internal/mq/consumer_task.go
go test ./apps/im/...
```

**这一步先不调用 `StartConsumerTask`，保持 Kafka 关闭**
```
StartConsumerTask()
    ↓
后台执行 consumer.Run()
    ↓
异常退出 → 向 errors 通道报告错误
循环结束 → 关闭 done 通道

Stop()
    ↓
取消上下文 → 关闭 Reader → 等待循环结束
```

#### 9.把 `ConsumerTask` 接入入口，完成两件事：

- 服务退出时，停止消费者并等待它结束。
- 消费发生错误时，结束进程，避免消费者停止后服务仍继续受理消息。
**1. 新建入口辅助文件**

新建 consumer_runtime.go，注意它和 `im.go` 一样属于 `package main`：

```go
package main

import (
	"context"
	"fmt"
	"os"

	chatmq "baiyun/apps/im/ws/internal/mq"
	"baiyun/apps/im/ws/internal/svc"

	"github.com/zeromicro/go-zero/core/proc"
)

func startChatConsumer(svcCtx *svc.ServiceContext) (func(), error) {
	// 未启用Kafka时，返回一个不做任何操作的停止函数。
	if svcCtx.ChatConsumer == nil {
		return func() {}, nil
	}

	task, err := chatmq.StartConsumerTask(
		context.Background(),
		svcCtx.ChatConsumer,
	)
	if err != nil {
		return nil, err
	}

	stop := func() {
		if err := task.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "关闭Kafka消费者失败：", err)
		}
	}

	// Linux收到退出信号时，由go-zero调用停止函数。
	proc.AddShutdownListener(stop)

	go func() {
		err, ok := <-task.Errors()

		// 通道正常关闭，或者没有消费错误。
		if !ok || err == nil {
			return
		}

		fmt.Fprintln(
			os.Stderr,
			"Kafka消费者异常，服务即将退出：",
			err,
		)

		// os.Exit不会执行defer，因此在这里显式清理。
		stop()

		if closeErr := svcCtx.ChatProducer.Close(); closeErr != nil {
			fmt.Fprintln(
				os.Stderr,
				"关闭Kafka生产者失败：",
				closeErr,
			)
		}

		os.Exit(1)
	}()

	return stop, nil
}
```

这里返回的 `func()` 就是停止函数，入口可以保存它，在退出时调用。`task.Stop()` 内部已有 `sync.Once`，多处调用也只会清理一次。

**2. 修改入口**

在 [im.go](E:/code/baiyun/apps/im/ws/im.go) 中删除：

```go
defer ctx.ChatConsumer.Close()
```

改由 `ConsumerTask.Stop()` 负责取消、关闭和等待，避免重复关闭 Reader。

在：

```go
handler.RegisterHandlers(server, ctx)
```

之后增加：

```go
stopConsumer, err := startChatConsumer(ctx)
if err != nil {
	_ = ctx.ChatConsumer.Close()
	panic(err)
}
defer stopConsumer()
```

后面继续保留原来的：

```go
fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
server.Start()
```

保留已有的：

```go
defer ctx.ChatProducer.Close()
```

**3. 检查代码**

在项目根目录执行：

```
gofmt -w apps/im/ws/consumer_runtime.go apps/im/ws/im.go
go test ./apps/im/...
```

这版消费故障采用**清理后退出进程**，由容器重启策略恢复；它还不是完整的 WebSocket 在途请求排空方案。Linux 退出清理由 go-zero 信号监听接入，Windows 的 Ctrl+C 清理还需单独处理。


#### 10.接入**单聊消息发布到 Kafka 的分支**
先区分两个结果：

|状态|含义|
|---|---|
|`accepted`|Kafka 已确认受理，尚不代表 MongoDB 已保存|
|`unknown`|发布未获得确认，消息可能已经入队，不能直接重发|

**1. 新增受理结果结构体**

在 [message.go](E:/code/baiyun/apps/im/ws/internal/types/message.go) 末尾增加：

```go
// ChatPublishResult 表示发布结果，不表示数据库保存或接收方送达。
type ChatPublishResult struct {
	Type       string `json:"type"`
	Status     string `json:"status"`
	ID         string `json:"id"`
	FromUserID int64  `json:"fromUserId"`
	ToUserID   int64  `json:"toUserId"`
	Content    string `json:"content"`
	SentAt     int64  `json:"sentAt"`
	Message    string `json:"message,omitempty"`
}
```

**2. 新增发布逻辑**

新建 [publishmessage.go](E:/code/baiyun/apps/im/ws/internal/logic/publishmessage.go)：

```go
package logic

import (
	"encoding/json"
	"errors"

	chatmq "baiyun/apps/im/ws/internal/mq"
	"baiyun/apps/im/ws/internal/types"
)

func (l *WsConnectLogic) publishChatMessage(
	fromID int64,
	req *types.SendMessageRequest,
) ([]byte, error) {
	if l.svcCtx.ChatProducer == nil {
		return nil, errors.New("Kafka生产者不可用")
	}

	// 同一条事件只生成一次ID，后续落库继续使用它。
	event, err := chatmq.NewChatEvent(
		fromID,
		req.ToUserID,
		req.Content,
	)
	if err != nil {
		return nil, err
	}

	result := types.ChatPublishResult{
		Type:       "chat_publish_result",
		Status:     "accepted",
		ID:         event.ID,
		FromUserID: event.FromUserID,
		ToUserID:   event.ToUserID,
		Content:    event.Content,
		SentAt:     event.SentAt,
	}

	// 发布前准备好响应，避免发布成功后才发现响应编码失败。
	acceptedData, err := json.Marshal(result)
	if err != nil {
		return nil, errors.New("编码消息受理结果失败")
	}

	result.Status = "unknown"
	result.Message = "受理结果尚未确认，请勿直接重复发送，请按消息ID核对历史记录"

	unknownData, err := json.Marshal(result)
	if err != nil {
		return nil, errors.New("编码消息受理结果失败")
	}

	if err := l.svcCtx.ChatProducer.Publish(l.ctx, event); err != nil {
		l.Errorf(
			"Kafka发布未获得确认，message_id=%s: %v",
			event.ID,
			err,
		)

		// 发布超时也可能已经入队，不能断言消息发送失败。
		return unknownData, nil
	}

	return acceptedData, nil
}
```

这里返回 `unknownData, nil`，是为了让 handler 发送明确的“结果未知”状态，而不是把它变成普通失败提示。

**发布失败时，不要再调用同步 MongoDB 保存，也不要自动生成新事件重试**，否则可能出现两条重复消息。

**3. 在发送逻辑中选择分支**

在 [sendmessage.go](E:/code/baiyun/apps/im/ws/internal/logic/sendmessage.go) 中，找到权限检查：

```go
if err := l.CheckChatPermission(fromID, req.ToUserID); err != nil {
	return nil, err
}
```

紧接着增加：

```go
if l.svcCtx.Config.Kafka.Enabled {
	return l.publishChatMessage(fromID, req)
}
```

下面原来的同步保存、推送代码全部保留。这样流程是：

```
校验参数 → 群聊沿用原流程 → 检查好友权限
                              ↓
                    Kafka开关是否开启？
                       ↙           ↘
                     开启          关闭
                      ↓             ↓
                   发布事件      原同步保存与推送
                      ↓
                返回accepted或unknown
```

**4. 检查**

在项目根目录执行：

```
gofmt -w apps/im/ws/internal/types/message.go apps/im/ws/internal/logic/publishmessage.go apps/im/ws/internal/logic/sendmessage.go
go test ./apps/im/...
```


#### 11.消费者保存成功后，通知发送方“消息已保存”。
目前消费者只向接收方推送，发送方只能收到 Kafka 的受理结果。

将 [delivery.go](E:/code/baiyun/apps/im/ws/internal/mq/delivery.go) 替换为：

```go
package mq

import (
	"context"
	"encoding/json"
	"fmt"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/types"

	"github.com/gorilla/websocket"
)

func (c *Consumer) forwardMessage(
	ctx context.Context,
	record *immodels.ChatLog,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	message := types.ChatMessage{
		ID:         record.ID.Hex(),
		Type:       "chat",
		Delivery:   "stored",
		FromUserID: record.FromUserID,
		ToUserID:   record.ToUserID,
		Content:    record.Content,
		SentAt:     record.SentAt,
	}

	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("编码接收方消息失败: %w", err)
	}

	// 先向接收人的在线连接推送。
	successCount, err := c.sendToUser(
		ctx,
		record.ToUserID,
		data,
	)
	if err != nil {
		return err
	}\

	// forwarded仅表示至少一条接收方连接写入成功。
	if successCount > 0 {
		message.Delivery = "forwarded"
	}

	result, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("编码发送方保存结果失败: %w", err)
	}

	// 再通知发送人的在线连接，消息已经保存。
	_, err = c.sendToUser(
		ctx,
		record.FromUserID,
		result,
	)
	return err
}

// sendToUser向用户当前所有在线连接发送数据。
// 返回网络写入成功的连接数，不代表客户端确认收到。
func (c *Consumer) sendToUser(
	ctx context.Context,
	userID int64,
	data []byte,
) (int, error) {
	successCount := 0
	targets := c.connections.Get(userID)

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return successCount, err
		}

		if err := target.SendContext(
			ctx,
			websocket.TextMessage,
			data,
		); err != nil {
			_ = target.Close()

			if ctx.Err() != nil {
				return successCount, ctx.Err()
			}

			// 失效连接关闭后，继续尝试其他连接。
			continue
		}

		successCount++
	}

	return successCount, ctx.Err()
}
```

现在发送方会收到两种不同的通知：

|通知|含义|
|---|---|
|`chat_publish_result / accepted`|Kafka 已确认受理|
|`chat / stored`|MongoDB 已保存|
|`chat / forwarded`|MongoDB 已保存，且至少一条接收方连接写入成功|

**`forwarded` 不代表对方已读，也不是客户端接收确认。** 双方离线或连接失效时，通过历史记录查看消息；这里的实时通知仍是尽力发送。

还有一个必须处理的顺序问题：消费者可能很快，导致发送方**先收到 `chat`，后收到 `accepted`**。两者使用同一个消息 ID，下一步前端要按 ID 合并，不能把“已保存”退回“已受理”。

保存后执行：

```
gofmt -w apps/im/ws/internal/mq/delivery.go
go test ./apps/im/...
```

保持 Kafka 关闭。下一步适配前端状态和消息去重。

#### 12.补**前端协议校验和状态合并规则**


#### 13.修改 **Go 压测引擎**。先让它识别 Kafka 受理响应，避免误报“非法消息”，同时保留原来的保存、实收统计。