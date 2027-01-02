package events

import (
	"context"
	"time"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/interactive/repository"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
)

type InteractiveReadEventBatchConsumer struct {
	client sarama.Client
	repo   repository.InteractiveRepository
	l      logger.LoggerV1
}

func NewInteractiveReadEventBatchConsumer(client sarama.Client, repo repository.InteractiveRepository, l logger.LoggerV1) *InteractiveReadEventBatchConsumer {
	return &InteractiveReadEventBatchConsumer{
		client: client,
		repo:   repo,
		l:      l,
	}
}

func (k *InteractiveReadEventBatchConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("interactive", k.client)
	if err != nil {
		return err
	}
	go func() {
		for {
			err := cg.Consume(context.Background(),
				[]string{"read_article"},
				saramax.NewBatchHandler[ReadEvent](k.l, k.Consume))
			if err != nil {
				k.l.Error("消费消息失败", logger.Error(err))
			}
		}
	}()
	return err
}

func (k *InteractiveReadEventBatchConsumer) Consume(msg []*sarama.ConsumerMessage, ts []ReadEvent) error {
	if len(ts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(ts))
	bizs := make([]string, 0, len(ts))
	for _, evt := range ts {
		ids = append(ids, evt.Aid)
		bizs = append(bizs, "article")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := k.repo.BatchIncrReadCnt(ctx, bizs, ids)
	if err != nil {
		if k.l != nil {
			k.l.Error("批量增加阅读量失败",
				logger.Field{Key: "ids", Value: ids},
				logger.Error(err))
		}
		return err
	}
	return nil
}
