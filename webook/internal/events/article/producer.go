package article

import (
	"context"
	"encoding/json"

	"github.com/IBM/sarama"
)

// TopicSyncArticleSearch 须与 search/events/article.go 中 topicSyncArticle 一致。
const TopicSyncArticleSearch = "sync_article_event"

// ArticleSearchSyncEvent JSON 形态须与 search/events/article.go 中 ArticleEvent 一致。
type ArticleSearchSyncEvent struct {
	Id      int64  `json:"id"`
	Title   string `json:"title"`
	Status  int32  `json:"status"`
	Content string `json:"content"`
}

const TopicArticleFeed = "article_feed_event"

type ArticleFeedPublishEvent struct {
	Uid   int64  `json:"uid"`
	Aid   int64  `json:"aid"`
	Title string `json:"title,omitempty"`
}

type Producer interface {
	ProduceReadEvent(ctx context.Context, evt ReadEvent) error
	ProduceReadEventV1(ctx context.Context, v1 ReadEventV1) error
	ProduceArticleSearchSyncEvent(ctx context.Context, evt ArticleSearchSyncEvent) error
	ProduceArticleFeedEvent(ctx context.Context, evt ArticleFeedPublishEvent) error
}

type KafkaProducer struct {
	producer sarama.SyncProducer
}

func (k *KafkaProducer) ProduceReadEventV1(ctx context.Context, v1 ReadEventV1) error {
	//TODO implement me
	panic("implement me")
}

func (k *KafkaProducer) ProduceReadEvent(ctx context.Context, evt ReadEvent) error {
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, _, err = k.producer.SendMessage(&sarama.ProducerMessage{
		Topic: "read_article",
		Value: sarama.ByteEncoder(data),
	})
	return err
}

func (k *KafkaProducer) ProduceArticleSearchSyncEvent(ctx context.Context, evt ArticleSearchSyncEvent) error {
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, _, err = k.producer.SendMessage(&sarama.ProducerMessage{
		Topic: TopicSyncArticleSearch,
		Value: sarama.ByteEncoder(data),
	})
	return err
}

func (k *KafkaProducer) ProduceArticleFeedEvent(ctx context.Context, evt ArticleFeedPublishEvent) error {
	if k.producer == nil || evt.Uid <= 0 || evt.Aid <= 0 {
		return nil
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, _, err = k.producer.SendMessage(&sarama.ProducerMessage{
		Topic: TopicArticleFeed,
		Value: sarama.ByteEncoder(data),
	})
	return err
}

func NewKafkaProducer(pc sarama.SyncProducer) Producer {
	return &KafkaProducer{
		producer: pc,
	}
}

type ReadEvent struct {
	Uid int64
	Aid int64
}

type ReadEventV1 struct {
	Uids []int64
	Aids []int64
}
