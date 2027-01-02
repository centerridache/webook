package cache

import (
	"context"
	"errors"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFeedRedis struct {
	redis.Cmdable
	val string
	err error
}

func (f *fakeFeedRedis) Get(_ context.Context, _ string) *redis.StringCmd {
	return redis.NewStringResult(f.val, f.err)
}

func TestFeedEventCache_GetFollowees_ErrorHandling(t *testing.T) {
	t.Run("redis.Nil returns FolloweesNotFound", func(t *testing.T) {
		c := NewFeedEventCache(&fakeFeedRedis{err: redis.Nil})
		_, err := c.GetFollowees(context.Background(), 1)
		assert.ErrorIs(t, err, FolloweesNotFound)
	})

	t.Run("non-Nil redis error returned directly instead of json unmarshal error", func(t *testing.T) {
		connErr := errors.New("dial tcp: connection refused")
		c := NewFeedEventCache(&fakeFeedRedis{err: connErr})
		_, err := c.GetFollowees(context.Background(), 1)
		require.Error(t, err)
		assert.ErrorIs(t, err, connErr)
	})

	t.Run("valid cached json unmarshaled", func(t *testing.T) {
		c := NewFeedEventCache(&fakeFeedRedis{val: "[10,20,30]"})
		got, err := c.GetFollowees(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, []int64{10, 20, 30}, got)
	})
}
