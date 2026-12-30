package cache

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestRedisRecommendSeenStore_MarkAndFilter(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	store := NewRedisRecommendSeenStore(cmd)

	addCmd := redis.NewIntCmd(context.Background())
	addCmd.SetVal(2)
	cmd.EXPECT().SAdd(gomock.Any(), "rec:seen:u:7", "101", "102").Return(addCmd)

	expCmd := redis.NewBoolCmd(context.Background())
	expCmd.SetVal(true)
	cmd.EXPECT().Expire(gomock.Any(), "rec:seen:u:7", recommendSeenTTL).Return(expCmd)

	require.NoError(t, store.MarkSeen(context.Background(), "u:7", []int64{101, 102}))

	smCmd := redis.NewStringSliceCmd(context.Background())
	smCmd.SetVal([]string{"101", "102"})
	cmd.EXPECT().SMembers(gomock.Any(), "rec:seen:u:7").Return(smCmd)

	seen, err := store.FilterSeen(context.Background(), "u:7", []int64{101, 102, 103})
	require.NoError(t, err)
	assert.True(t, seen[101])
	assert.True(t, seen[102])
	assert.False(t, seen[103])
}
