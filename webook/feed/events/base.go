package events

import (
	"context"
	"time"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/service"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
)

const topicFeedEvent = "feed_event"

type FeedEvent struct {
	Type     string            `json:"type"`
	Metadata map[string]string `json:"metadata"`
}

type FeedEventConsumer struct {
	client sarama.Client
	l      logger.LoggerV1
	svc    service.FeedService
}

func NewFeedEventConsumer(
	client sarama.Client,
	l logger.LoggerV1,
	svc service.FeedService) *FeedEventConsumer {
	return &FeedEventConsumer{
		svc:    svc,
		client: client,
		l:      l,
	}
}

func (r *FeedEventConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("feed_event", r.client)
	if err != nil {
		return err
	}
	go func() {
		for {
			err := cg.Consume(context.Background(),
				[]string{topicFeedEvent},
				saramax.NewHandler[FeedEvent](r.l, r.Consume))
			if err != nil {
				r.l.Error("feed_event 消费循环异常，稍后重连", logger.Error(err))
				time.Sleep(time.Second)
			}
		}
	}()
	return nil
}

func (r *FeedEventConsumer) Consume(msg *sarama.ConsumerMessage,
	evt FeedEvent) error {
	if evt.Type == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return r.svc.CreateFeedEvent(ctx, domain.FeedEvent{
		Type: evt.Type,
		Ext:  evt.Metadata,
	})
}
