package events

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/webook-project/webook/webook/pkg/logger"
)

type fakeConsumerGroup struct {
	calls  atomic.Int32
	cancel context.CancelFunc
}

func (f *fakeConsumerGroup) Consume(ctx context.Context, topics []string, handler sarama.ConsumerGroupHandler) error {
	n := f.calls.Add(1)
	if n == 1 {
		return errors.New("rebalance error")
	}
	f.cancel()
	return ctx.Err()
}

func (f *fakeConsumerGroup) Errors() <-chan error { return nil }
func (f *fakeConsumerGroup) Close() error         { return nil }
func (f *fakeConsumerGroup) Pause(partitions map[string][]int32) {
}
func (f *fakeConsumerGroup) Resume(partitions map[string][]int32) {
}
func (f *fakeConsumerGroup) PauseAll()  {}
func (f *fakeConsumerGroup) ResumeAll() {}

func TestPaymentEventConsumer_consumeLoop_RetriesAndExitsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cg := &fakeConsumerGroup{cancel: cancel}
	consumer := &PaymentEventConsumer{l: logger.NewNoOpLogger()}

	done := make(chan struct{})
	go func() {
		consumer.consumeLoop(ctx, cg, time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("consumeLoop did not exit after context cancellation")
	}
	assert.GreaterOrEqual(t, cg.calls.Load(), int32(2))
}
