package cache

import (
	"context"
	"errors"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestRedisNoticeUnreadStore_IncrGetClear(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	store := NewRedisNoticeUnreadStore(cmd)
	ctx := context.Background()

	// Incr calls INCR + EXPIRE 30 days
	incrCmd := redis.NewIntCmd(ctx)
	incrCmd.SetVal(1)
	cmd.EXPECT().Incr(gomock.Any(), "feed:notice:unread:42").Return(incrCmd)

	expCmd := redis.NewBoolCmd(ctx)
	expCmd.SetVal(true)
	cmd.EXPECT().Expire(gomock.Any(), "feed:notice:unread:42", noticeUnreadTTL).Return(expCmd)

	require.NoError(t, store.Incr(ctx, 42))

	// Get positive count
	getCmd := redis.NewStringCmd(ctx)
	getCmd.SetVal("5")
	cmd.EXPECT().Get(gomock.Any(), "feed:notice:unread:42").Return(getCmd)

	got, err := store.Get(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, int64(5), got)

	// Clear calls DEL
	delCmd := redis.NewIntCmd(ctx)
	delCmd.SetVal(1)
	cmd.EXPECT().Del(gomock.Any(), "feed:notice:unread:42").Return(delCmd)

	require.NoError(t, store.Clear(ctx, 42))
}

func TestRedisNoticeUnreadStore_GetEdgeCasesAndNoOps(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	store := NewRedisNoticeUnreadStore(cmd)
	ctx := context.Background()

	// uid <= 0 are strict no-ops (no Redis commands issued)
	require.NoError(t, store.Incr(ctx, 0))
	require.NoError(t, store.Incr(ctx, -3))
	require.NoError(t, store.Clear(ctx, 0))
	require.NoError(t, store.Clear(ctx, -3))
	cnt, err := store.Get(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(0), cnt)

	// redis.Nil -> 0, nil
	nilCmd := redis.NewStringCmd(ctx)
	nilCmd.SetErr(redis.Nil)
	cmd.EXPECT().Get(gomock.Any(), "feed:notice:unread:9").Return(nilCmd)

	cnt, err = store.Get(ctx, 9)
	require.NoError(t, err)
	assert.Equal(t, int64(0), cnt)

	// Negative value clamped to 0
	negCmd := redis.NewStringCmd(ctx)
	negCmd.SetVal("-7")
	cmd.EXPECT().Get(gomock.Any(), "feed:notice:unread:9").Return(negCmd)

	cnt, err = store.Get(ctx, 9)
	require.NoError(t, err)
	assert.Equal(t, int64(0), cnt)

	// Redis error propagated
	errCmd := redis.NewStringCmd(ctx)
	errCmd.SetErr(errors.New("redis down"))
	cmd.EXPECT().Get(gomock.Any(), "feed:notice:unread:9").Return(errCmd)

	_, err = store.Get(ctx, 9)
	require.Error(t, err)

	// Nil client is safe no-op
	nilStore := NewRedisNoticeUnreadStore(nil)
	require.NoError(t, nilStore.Incr(ctx, 1))
	require.NoError(t, nilStore.Clear(ctx, 1))
	cnt, err = nilStore.Get(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(0), cnt)
}
