package events

import (
	"context"
	"errors"
	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
	"github.com/webook-project/webook/webook/search/domain"
	"github.com/webook-project/webook/webook/search/service"
	"time"
)

// 与主站 internal/events/article.TopicSyncArticleSearch 保持一致。
const topicSyncArticle = "sync_article_event"

type ArticleConsumer struct {
	syncSvc service.SyncService
	client  sarama.Client
	l       logger.LoggerV1
}

func NewArticleConsumer(client sarama.Client,
	l logger.LoggerV1,
	svc service.SyncService) *ArticleConsumer {
	return &ArticleConsumer{
		syncSvc: svc,
		client:  client,
		l:       l,
	}
}

type ArticleEvent struct {
	Id      int64  `json:"id"`
	Title   string `json:"title"`
	Status  int32  `json:"status"`
	Content string `json:"content"`
}

func (a *ArticleConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("sync_article",
		a.client)
	if err != nil {
		return err
	}
	ctx := context.Background()
	go func() {
		for {
			err := cg.Consume(ctx,
				[]string{topicSyncArticle},
				saramax.NewHandler[ArticleEvent](a.l, a.Consume))
			if err != nil {
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					return
				}
				a.l.Error("退出了消费循环异常", logger.Error(err))
				time.Sleep(time.Second)
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
	return err
}

func (a *ArticleConsumer) Consume(sg *sarama.ConsumerMessage,
	evt ArticleEvent) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return a.syncSvc.InputArticle(ctx, a.toDomain(evt))
}

func (a *ArticleConsumer) toDomain(article ArticleEvent) domain.Article {
	return domain.Article{
		Id:      article.Id,
		Title:   article.Title,
		Status:  article.Status,
		Content: article.Content,
	}
}
