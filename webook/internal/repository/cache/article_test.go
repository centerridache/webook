package cache

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestRedisArticleCache_SetFirstPage_DoesNotMutateCallerSlice(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var cachedBytes []byte
	cmd := redismocks.NewMockCmdable(ctrl)
	cmd.EXPECT().Set(gomock.Any(), "article:first_page:42", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, val any, _ any) *redis.StatusCmd {
			cachedBytes = append([]byte(nil), val.([]byte)...)
			res := redis.NewStatusCmd(context.Background())
			res.SetVal("OK")
			return res
		})

	fullContent := strings.Repeat("这是一段非常长的文章正文内容，用于验证摘要截断不会修改原切片。", 10)
	input := []domain.Article{
		{Id: 1, Title: "长文", Content: fullContent},
	}

	c := NewRedisArticleCache(cmd)
	require.NoError(t, c.SetFirstPage(context.Background(), 42, input))

	// Caller's slice must remain untouched
	assert.Equal(t, fullContent, input[0].Content)

	// Redis cached version must store Abstract()
	var cached []domain.Article
	require.NoError(t, json.Unmarshal(cachedBytes, &cached))
	require.Len(t, cached, 1)
	assert.Equal(t, input[0].Abstract(), cached[0].Content)
	assert.NotEqual(t, fullContent, cached[0].Content)
}
