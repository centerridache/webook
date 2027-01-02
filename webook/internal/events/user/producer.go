package user

import (
	"context"
	"encoding/json"

	"github.com/IBM/sarama"
)

// TopicSyncUser 须与 search/events/user.go 中 topicSyncUser 保持一致。
const TopicSyncUser = "sync_user_event"

// SyncUserEvent JSON 结构须与 search/events/user.go 中 UserEvent 保持一致。
type SyncUserEvent struct {
	Id       int64  `json:"id"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Nickname string `json:"nickname"`
}

type Producer interface {
	ProduceSyncUserEvent(ctx context.Context, evt SyncUserEvent) error
}

type SaramaSyncProducer struct {
	producer sarama.SyncProducer
}

func NewSaramaSyncProducer(producer sarama.SyncProducer) *SaramaSyncProducer {
	return &SaramaSyncProducer{producer: producer}
}

func (p *SaramaSyncProducer) ProduceSyncUserEvent(ctx context.Context, evt SyncUserEvent) error {
	if p == nil || p.producer == nil || evt.Id <= 0 {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, _, err = p.producer.SendMessage(&sarama.ProducerMessage{
		Topic: TopicSyncUser,
		Value: sarama.ByteEncoder(data),
	})
	return err
}
