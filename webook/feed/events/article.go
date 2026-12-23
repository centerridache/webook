package events

import (
	"context"
	"strconv"
	"time"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/service"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
)

const topicArticleEvent = "article_feed_event"

type ArticlePublishedEvent struct {
	Uid   int64  `json:"uid"`
	Aid   int64  `json:"aid"`
	Title string `json:"title,omitempty"`
}

type ArticleEventConsumer struct {
	client sarama.Client
	l      logger.LoggerV1
	svc    service.FeedService
}

func NewArticleEventConsumer(
	client sarama.Client,
	l logger.LoggerV1,
	svc service.FeedService) *ArticleEventConsumer {
	return &ArticleEventConsumer{
		svc:    svc,
		client: client,
		l:      l,
	}
}

func (r *ArticleEventConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("articleFeed", r.client)
	if err != nil {
		return err
	}
	go func() {
		for {
			err := cg.Consume(context.Background(),
				[]string{topicArticleEvent},
				saramax.NewHandler[ArticlePublishedEvent](r.l, r.Consume))
			if err != nil {
				r.l.Error("article_feed_event 消费循环异常，稍后重连", logger.Error(err))
				time.Sleep(time.Second)
			}
		}
	}()
	return nil
}

func (r *ArticleEventConsumer) Consume(msg *sarama.ConsumerMessage,
	evt ArticlePublishedEvent) error {
	if evt.Uid <= 0 || evt.Aid <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ext := map[string]string{
		"uid": strconv.FormatInt(evt.Uid, 10),
		"aid": strconv.FormatInt(evt.Aid, 10),
	}
	if evt.Title != "" {
		ext["title"] = evt.Title
	}
	return r.svc.CreateFeedEvent(ctx, domain.FeedEvent{
		Type: service.ArticleEventName,
		Ext:  ext,
	})
}
