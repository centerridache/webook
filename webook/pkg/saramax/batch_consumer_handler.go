package saramax

import (
	"context"
	"encoding/json"
	"time"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/pkg/logger"
)

type BatchHandler[T any] struct {
	l  logger.LoggerV1
	fn func(msgs []*sarama.ConsumerMessage, ts []T) error
	// 用 option 模式来设置这个 batchSize 和 batchDuration
	batchSize     int
	batchDuration time.Duration
}

func NewBatchHandler[T any](l logger.LoggerV1, fn func(msgs []*sarama.ConsumerMessage, ts []T) error) *BatchHandler[T] {
	return &BatchHandler[T]{
		l:             l,
		fn:            fn,
		batchSize:     10,
		batchDuration: time.Second,
	}
}

func (b *BatchHandler[T]) Setup(session sarama.ConsumerGroupSession) error {
	return nil
}

func (b *BatchHandler[T]) Cleanup(session sarama.ConsumerGroupSession) error {
	return nil
}

func (b *BatchHandler[T]) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	// 代表的是和kafka的会话（从建立连接到连接彻底断掉的那一段时间）
	msgsCh := claim.Messages()
	batchSize := b.batchSize
	for {
		ctx, cancel := context.WithTimeout(context.Background(), b.batchDuration)
		msgs := make([]*sarama.ConsumerMessage, 0, batchSize)
		ts := make([]T, 0, batchSize)
		done := false
		closed := false
		for i := 0; i < batchSize && !done; i++ {
			select {
			case <-ctx.Done():
				done = true
			case msg, ok := <-msgsCh:
				if !ok {
					// 消费者被关闭了，先退出收集循环并刷完已缓冲的消息
					closed = true
					done = true
					break
				}
				var t T
				err := json.Unmarshal(msg.Value, &t)
				if err != nil {
					if b.l != nil {
						b.l.Error("反序列化消息失败", logger.Error(err),
							logger.String("topic", msg.Topic),
							logger.Int32("partition", msg.Partition),
							logger.Int64("offset", msg.Offset))
					}
					continue
				}
				msgs = append(msgs, msg)
				ts = append(ts, t)
			}
		}
		cancel()
		if len(msgs) > 0 {
			err := b.fn(msgs, ts)
			if err != nil {
				if b.l != nil {
					b.l.Error("调用业务批量接口处理消息失败",
						logger.Error(err))
				}
			} else {
				for _, msg := range msgs {
					session.MarkMessage(msg, "")
				}
			}
		}
		if closed {
			return nil
		}
	}
}
