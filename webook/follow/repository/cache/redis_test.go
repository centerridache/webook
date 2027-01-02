package cache

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/follow/domain"
)

type fakeFollowRedis struct {
	redis.Cmdable
	hashes map[string]map[string]string
	ttls   map[string]time.Duration
}

func newFakeFollowRedis() *fakeFollowRedis {
	return &fakeFollowRedis{
		hashes: make(map[string]map[string]string),
		ttls:   make(map[string]time.Duration),
	}
}

func (f *fakeFollowRedis) Eval(_ context.Context, script string, keys []string, args ...interface{}) *redis.Cmd {
	// Simulate luaIncrStaticsFieldIfPresent: only HINCRBY if key exists
	if len(keys) != 1 || len(args) != 2 {
		return redis.NewCmdResult(int64(0), nil)
	}
	key := keys[0]
	field, _ := args[0].(string)
	delta, _ := args[1].(int64)
	h, ok := f.hashes[key]
	if !ok {
		return redis.NewCmdResult(int64(0), nil)
	}
	cur, _ := strconv.ParseInt(h[field], 10, 64)
	h[field] = strconv.FormatInt(cur+delta, 10)
	return redis.NewCmdResult(int64(1), nil)
}

func (f *fakeFollowRedis) HGetAll(_ context.Context, key string) *redis.MapStringStringCmd {
	res := make(map[string]string)
	for k, v := range f.hashes[key] {
		res[k] = v
	}
	return redis.NewMapStringStringResult(res, nil)
}

func (f *fakeFollowRedis) HMSet(_ context.Context, key string, values ...interface{}) *redis.BoolCmd {
	if _, ok := f.hashes[key]; !ok {
		f.hashes[key] = make(map[string]string)
	}
	for i := 0; i+1 < len(values); i += 2 {
		k, _ := values[i].(string)
		switch v := values[i+1].(type) {
		case int64:
			f.hashes[key][k] = strconv.FormatInt(v, 10)
		case string:
			f.hashes[key][k] = v
		}
	}
	return redis.NewBoolResult(true, nil)
}

func (f *fakeFollowRedis) Expire(_ context.Context, key string, expiration time.Duration) *redis.BoolCmd {
	f.ttls[key] = expiration
	return redis.NewBoolResult(true, nil)
}

func TestRedisFollowCache_ColdCacheDoesNotCreatePartialHash(t *testing.T) {
	rdb := newFakeFollowRedis()
	c := NewRedisFollowCache(rdb)

	// Cold cache: Follow / CancelFollow must NOT create keys
	require.NoError(t, c.Follow(context.Background(), 1, 2))
	require.NoError(t, c.CancelFollow(context.Background(), 1, 2))

	_, err := c.StaticsInfo(context.Background(), 1)
	assert.ErrorIs(t, err, ErrKeyNotExist)
	_, err = c.StaticsInfo(context.Background(), 2)
	assert.ErrorIs(t, err, ErrKeyNotExist)
	assert.Empty(t, rdb.hashes)

	// Warm cache via SetStaticsInfo sets TTL and updates counters accurately
	require.NoError(t, c.SetStaticsInfo(context.Background(), 1, domain.FollowStatics{Followees: 3, Followers: 4}))
	require.NoError(t, c.SetStaticsInfo(context.Background(), 2, domain.FollowStatics{Followees: 5, Followers: 6}))
	assert.Equal(t, 24*time.Hour, rdb.ttls["follow:statics:1"])
	assert.Equal(t, 24*time.Hour, rdb.ttls["follow:statics:2"])

	require.NoError(t, c.Follow(context.Background(), 1, 2))
	s1, err := c.StaticsInfo(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, domain.FollowStatics{Followees: 4, Followers: 4}, s1)

	s2, err := c.StaticsInfo(context.Background(), 2)
	require.NoError(t, err)
	assert.Equal(t, domain.FollowStatics{Followees: 5, Followers: 7}, s2)

	require.NoError(t, c.CancelFollow(context.Background(), 1, 2))
	s1, err = c.StaticsInfo(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, domain.FollowStatics{Followees: 3, Followers: 4}, s1)
}
