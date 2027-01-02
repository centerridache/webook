package fixer

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/migrator"
)

type dummyEntity struct{}

func (dummyEntity) ID() int64                     { return 1 }
func (dummyEntity) CompareTo(migrator.Entity) bool { return true }

type fakeFixerConsumerGroup struct {
	calls  atomic.Int32
	cancel context.CancelFunc
}

func (f *fakeFixerConsumerGroup) Consume(ctx context.Context, topics []string, handler sarama.ConsumerGroupHandler) error {
	if f.calls.Add(1) == 1 {
		return errors.New("rebalance")
	}
	f.cancel()
	return ctx.Err()
}

func (f *fakeFixerConsumerGroup) Errors() <-chan error               { return nil }
func (f *fakeFixerConsumerGroup) Close() error                       { return nil }
func (f *fakeFixerConsumerGroup) Pause(map[string][]int32)           {}
func (f *fakeFixerConsumerGroup) Resume(map[string][]int32)          {}
func (f *fakeFixerConsumerGroup) PauseAll()                          {}
func (f *fakeFixerConsumerGroup) ResumeAll()                         {}

func TestConsumer_consumeLoop_RetriesAndExitsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cg := &fakeFixerConsumerGroup{cancel: cancel}
	c := &Consumer[dummyEntity]{
		l:     logger.NewNoOpLogger(),
		topic: "migrator_interactives",
	}

	done := make(chan struct{})
	go func() {
		c.consumeLoop(ctx, cg, time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("consumeLoop did not exit after context cancellation")
	}
	assert.GreaterOrEqual(t, cg.calls.Load(), int32(2))
}
