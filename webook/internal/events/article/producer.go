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

type Producer interface {
	ProduceReadEvent(ctx context.Context, evt ReadEvent) error
	ProduceReadEventV1(ctx context.Context, v1 ReadEventV1) error
	ProduceArticleSearchSyncEvent(ctx context.Context, evt ArticleSearchSyncEvent) error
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
