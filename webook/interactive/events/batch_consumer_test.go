package events

import (
	"context"
	"errors"
	"testing"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/interactive/repository"
)

type errInteractiveRepo struct {
	repository.InteractiveRepository
	err error
}

func (e *errInteractiveRepo) BatchIncrReadCnt(_ context.Context, _ []string, _ []int64) error {
	return e.err
}

func TestInteractiveReadEventBatchConsumer_ReturnsError(t *testing.T) {
	wantErr := errors.New("mysql timeout")
	c := NewInteractiveReadEventBatchConsumer(nil, &errInteractiveRepo{err: wantErr}, nil)

	err := c.Consume([]*sarama.ConsumerMessage{{}}, []ReadEvent{{Aid: 1, Uid: 2}})
	require.Error(t, err)
	assert.ErrorIs(t, err, wantErr)
}
