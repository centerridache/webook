package saramax

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSession struct {
	sarama.ConsumerGroupSession
	mu     sync.Mutex
	marked []*sarama.ConsumerMessage
}

func (f *fakeSession) MarkMessage(msg *sarama.ConsumerMessage, _ string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marked = append(f.marked, msg)
}

func (f *fakeSession) Context() context.Context {
	return context.Background()
}

type fakeClaim struct {
	sarama.ConsumerGroupClaim
	ch chan *sarama.ConsumerMessage
}

func (f *fakeClaim) Messages() <-chan *sarama.ConsumerMessage {
	return f.ch
}

type testEvent struct {
	ID int64 `json:"id"`
}

func makeMsg(t *testing.T, offset int64, evt testEvent) *sarama.ConsumerMessage {
	t.Helper()
	b, err := json.Marshal(evt)
	require.NoError(t, err)
	return &sarama.ConsumerMessage{
		Topic:     "read_article",
		Partition: 0,
		Offset:    offset,
		Value:     b,
	}
}

func TestBatchHandler_EmptyTickSkipped(t *testing.T) {
	called := 0
	h := NewBatchHandler[testEvent](nil, func(_ []*sarama.ConsumerMessage, _ []testEvent) error {
		called++
		return nil
	})
	h.batchDuration = 20 * time.Millisecond
	h.batchSize = 5

	ch := make(chan *sarama.ConsumerMessage)
	sess := &fakeSession{}
	claim := &fakeClaim{ch: ch}

	go func() {
		time.Sleep(65 * time.Millisecond)
		close(ch)
	}()

	err := h.ConsumeClaim(sess, claim)
	require.NoError(t, err)
	assert.Equal(t, 0, called, "empty ticks must not invoke business handler")
	assert.Empty(t, sess.marked)
}

func TestBatchHandler_ErrorDoesNotMarkMessages(t *testing.T) {
	called := 0
	h := NewBatchHandler[testEvent](nil, func(_ []*sarama.ConsumerMessage, ts []testEvent) error {
		called++
		assert.Len(t, ts, 2)
		return errors.New("db down")
	})
	h.batchDuration = 50 * time.Millisecond
	h.batchSize = 2

	ch := make(chan *sarama.ConsumerMessage, 2)
	ch <- makeMsg(t, 1, testEvent{ID: 10})
	ch <- makeMsg(t, 2, testEvent{ID: 20})
	close(ch)

	sess := &fakeSession{}
	err := h.ConsumeClaim(sess, &fakeClaim{ch: ch})
	require.NoError(t, err)
	assert.Equal(t, 1, called)
	assert.Empty(t, sess.marked, "failed batch must not mark messages")
}

func TestBatchHandler_CloseFlushesBufferedMessages(t *testing.T) {
	var got []testEvent
	h := NewBatchHandler[testEvent](nil, func(_ []*sarama.ConsumerMessage, ts []testEvent) error {
		got = append(got, ts...)
		return nil
	})
	h.batchDuration = 5 * time.Second
	h.batchSize = 10

	ch := make(chan *sarama.ConsumerMessage, 3)
	ch <- makeMsg(t, 1, testEvent{ID: 1})
	ch <- makeMsg(t, 2, testEvent{ID: 2})
	ch <- makeMsg(t, 3, testEvent{ID: 3})
	close(ch)

	sess := &fakeSession{}
	err := h.ConsumeClaim(sess, &fakeClaim{ch: ch})
	require.NoError(t, err)
	assert.Equal(t, []testEvent{{ID: 1}, {ID: 2}, {ID: 3}}, got)
	assert.Len(t, sess.marked, 3)
}
