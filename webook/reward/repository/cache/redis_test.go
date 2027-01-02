package cache

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/reward/domain"
)

type fakeDelCmdable struct {
	redis.Cmdable
	deletedKeys []string
}

func (f *fakeDelCmdable) Del(ctx context.Context, keys ...string) *redis.IntCmd {
	f.deletedKeys = append(f.deletedKeys, keys...)
	return redis.NewIntResult(int64(len(keys)), nil)
}

func TestRewardRedisCache_KeyIncludesAmountAndDeletes(t *testing.T) {
	cmd := &fakeDelCmdable{}
	c := &RewardRedisCache{client: cmd}

	r1 := domain.Reward{
		Uid: 10,
		Amt: 100,
		Target: domain.Target{
			Biz:   "article",
			BizId: 20,
		},
	}
	r2 := r1
	r2.Amt = 500

	k1 := c.codeURLKey(r1)
	k2 := c.codeURLKey(r2)
	assert.Equal(t, "reward:code_url:article:20:10:100", k1)
	assert.Equal(t, "reward:code_url:article:20:10:500", k2)
	assert.NotEqual(t, k1, k2)

	require.NoError(t, c.DeleteCachedCodeURL(context.Background(), r1))
	assert.Equal(t, []string{"reward:code_url:article:20:10:100"}, cmd.deletedKeys)
}
