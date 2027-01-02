package user

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubSyncProducer struct {
	messages []*sarama.ProducerMessage
	err      error
}

func (s *stubSyncProducer) SendMessage(msg *sarama.ProducerMessage) (int32, int64, error) {
	s.messages = append(s.messages, msg)
	return 0, 0, s.err
}

func (s *stubSyncProducer) SendMessages(msgs []*sarama.ProducerMessage) error {
	s.messages = append(s.messages, msgs...)
	return s.err
}

func (s *stubSyncProducer) Close() error                                 { return nil }
func (s *stubSyncProducer) TxnStatus() sarama.ProducerTxnStatusFlag      { return 0 }
func (s *stubSyncProducer) IsTransactional() bool                        { return false }
func (s *stubSyncProducer) BeginTxn() error                              { return nil }
func (s *stubSyncProducer) CommitTxn() error                             { return nil }
func (s *stubSyncProducer) AbortTxn() error                              { return nil }
func (s *stubSyncProducer) AddOffsetsToTxn(map[string][]*sarama.PartitionOffsetMetadata, string) error {
	return nil
}
func (s *stubSyncProducer) AddMessageToTxn(*sarama.ConsumerMessage, string, *string) error {
	return nil
}

func TestSaramaSyncProducer_ProduceSyncUserEvent(t *testing.T) {
	t.Run("emits exact topic and search JSON schema", func(t *testing.T) {
		stub := &stubSyncProducer{}
		p := NewSaramaSyncProducer(stub)

		evt := SyncUserEvent{
			Id:       101,
			Email:    "alice@example.com",
			Phone:    "13800138000",
			Nickname: "Alice",
		}
		err := p.ProduceSyncUserEvent(context.Background(), evt)
		require.NoError(t, err)
		require.Len(t, stub.messages, 1)

		msg := stub.messages[0]
		assert.Equal(t, "sync_user_event", msg.Topic)
		raw, err := msg.Value.Encode()
		require.NoError(t, err)

		var decoded map[string]any
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.Equal(t, float64(101), decoded["id"])
		assert.Equal(t, "alice@example.com", decoded["email"])
		assert.Equal(t, "13800138000", decoded["phone"])
		assert.Equal(t, "Alice", decoded["nickname"])
		assert.Len(t, decoded, 4)
	})

	t.Run("skips zero id and nil producer", func(t *testing.T) {
		stub := &stubSyncProducer{}
		p := NewSaramaSyncProducer(stub)
		require.NoError(t, p.ProduceSyncUserEvent(context.Background(), SyncUserEvent{Id: 0, Email: "a@b.com"}))
		assert.Empty(t, stub.messages)

		nilProd := NewSaramaSyncProducer(nil)
		require.NoError(t, nilProd.ProduceSyncUserEvent(context.Background(), SyncUserEvent{Id: 1}))
	})

	t.Run("honors canceled context and propagates send errors", func(t *testing.T) {
		stub := &stubSyncProducer{}
		p := NewSaramaSyncProducer(stub)

		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		err := p.ProduceSyncUserEvent(canceled, SyncUserEvent{Id: 1})
		assert.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, stub.messages)

		wantErr := errors.New("kafka broker down")
		errStub := &stubSyncProducer{err: wantErr}
		p2 := NewSaramaSyncProducer(errStub)
		assert.ErrorIs(t, p2.ProduceSyncUserEvent(context.Background(), SyncUserEvent{Id: 2}), wantErr)
	})
}
