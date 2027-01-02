package ratelimit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestRedisSlideWindowLimiter_UniqueMemberPerCall(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var members []string
	cmd := redismocks.NewMockCmdable(ctrl)
	cmd.EXPECT().Eval(gomock.Any(), luaSlideWindow, []string{"rl:ip:test"}, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, _ []string, args ...any) *redis.Cmd {
			require.Len(t, args, 4)
			assert.Equal(t, int64(1000), args[0])
			assert.Equal(t, 5, args[1])
			member, ok := args[3].(string)
			require.True(t, ok)
			require.NotEmpty(t, member)
			assert.True(t, strings.Contains(member, ":"))
			members = append(members, member)

			res := redis.NewCmd(context.Background())
			if len(members) > 5 {
				res.SetVal("true")
			} else {
				res.SetVal("false")
			}
			return res
		}).Times(6)

	limiter := NewRedisSlideWindowLimiter(cmd, time.Second, 5)
	seen := make(map[string]struct{}, 6)
	for i := 0; i < 6; i++ {
		limited, err := limiter.Limit(context.Background(), "rl:ip:test")
		require.NoError(t, err)
		if i < 5 {
			assert.False(t, limited)
		} else {
			assert.True(t, limited)
		}
	}
	for _, m := range members {
		_, dup := seen[m]
		assert.False(t, dup, "same-ms burst generated duplicate ZADD member: %s", m)
		seen[m] = struct{}{}
	}
}
