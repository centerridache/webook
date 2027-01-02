package cache

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/tag/domain"
)

type fakeTagRedis struct {
	redis.Cmdable
	lists map[string][]string
	ttls  map[string]time.Duration
}

func newFakeTagRedis() *fakeTagRedis {
	return &fakeTagRedis{
		lists: make(map[string][]string),
		ttls:  make(map[string]time.Duration),
	}
}

func (f *fakeTagRedis) Pipeline() redis.Pipeliner {
	return &fakeTagPipeliner{store: f}
}

func (f *fakeTagRedis) LRange(_ context.Context, key string, _, _ int64) *redis.StringSliceCmd {
	vals := append([]string(nil), f.lists[key]...)
	return redis.NewStringSliceResult(vals, nil)
}

func (f *fakeTagRedis) Del(_ context.Context, keys ...string) *redis.IntCmd {
	var n int64
	for _, k := range keys {
		if _, ok := f.lists[k]; ok {
			delete(f.lists, k)
			delete(f.ttls, k)
			n++
		}
	}
	return redis.NewIntResult(n, nil)
}

type fakeTagPipeliner struct {
	redis.Pipeliner
	store *fakeTagRedis
	ops   []func()
}

func (p *fakeTagPipeliner) RPush(_ context.Context, key string, values ...interface{}) *redis.IntCmd {
	p.ops = append(p.ops, func() {
		for _, v := range values {
			switch x := v.(type) {
			case []byte:
				p.store.lists[key] = append(p.store.lists[key], string(x))
			case string:
				p.store.lists[key] = append(p.store.lists[key], x)
			}
		}
	})
	return redis.NewIntResult(int64(len(values)), nil)
}

func (p *fakeTagPipeliner) Expire(_ context.Context, key string, expiration time.Duration) *redis.BoolCmd {
	p.ops = append(p.ops, func() {
		p.store.ttls[key] = expiration
	})
	return redis.NewBoolResult(true, nil)
}

func (p *fakeTagPipeliner) Exec(_ context.Context) ([]redis.Cmder, error) {
	for _, op := range p.ops {
		op()
	}
	p.ops = nil
	return nil, nil
}

func TestRedisTagCache_TTLAndEmptyMiss(t *testing.T) {
	rdb := newFakeTagRedis()
	c := NewRedisTagCache(rdb)

	// Cold cache: empty list must return ErrKeyNotExist (redis.Nil) so repo falls back to MySQL
	_, err := c.GetTags(context.Background(), 42)
	require.ErrorIs(t, err, ErrKeyNotExist)

	// Append must set a positive TTL (not 0)
	err = c.Append(context.Background(), 42, domain.Tag{Id: 10, Uid: 42, Name: "go"})
	require.NoError(t, err)

	ttl := rdb.ttls["tag:user_tags:42"]
	assert.Equal(t, 24*time.Hour, ttl)

	tags, err := c.GetTags(context.Background(), 42)
	require.NoError(t, err)
	require.Len(t, tags, 1)
	assert.Equal(t, domain.Tag{Id: 10, Uid: 42, Name: "go"}, tags[0])

	// Append with zero tags should be a no-op
	require.NoError(t, c.Append(context.Background(), 42))
}
