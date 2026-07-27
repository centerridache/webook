package article

import (
	"context"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
)

type HistoryReadEventConsumer struct {
	client sarama.Client
	l      logger.LoggerV1
}

func NewHistoryReadEventConsumer(client sarama.Client,
	l logger.LoggerV1) *HistoryReadEventConsumer {
	return &HistoryReadEventConsumer{
		client: client,

		l: l,
	}
}

func (k *HistoryReadEventConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("history_record", k.client)
	if err != nil {
		return err
	}
	go func() {
		err := cg.Consume(context.Background(),
			[]string{"read_article"},
			saramax.NewHandler[ReadEvent](k.l, k.Consume))
		if err != nil {
			k.l.Error("消费消息失败", logger.Error(err))
		}
	}()
	return err
}

func (k *HistoryReadEventConsumer) Consume(msg *sarama.ConsumerMessage, t ReadEvent) error {
	//ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	//defer cancel()
	//return k.repo.AddRecord(ctx, t.Aid, t.Uid)
	panic("implement me")
}
