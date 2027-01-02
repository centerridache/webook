package repository

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestCachedRankingRepository_ReplaceTopN_DoesNotMutateCallerOrRace(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var storedPayload []byte
	cmd := redismocks.NewMockCmdable(ctrl)
	cmd.EXPECT().Set(gomock.Any(), "RankingCache", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, val any, _ any) *redis.StatusCmd {
			if bs, ok := val.([]byte); ok {
				storedPayload = append([]byte(nil), bs...)
			}
			res := redis.NewStatusCmd(context.Background())
			res.SetVal("OK")
			return res
		}).AnyTimes()

	redisCache := cache.NewRedisRankingCache(cmd)
	localCache := cache.NewRankingLocalCache()
	repo := NewCachedRankingRepository(redisCache, localCache)

	input := []domain.Article{
		{Id: 1, Title: "A", Content: "full content A"},
		{Id: 2, Title: "B", Content: "full content B"},
	}

	require.NoError(t, repo.ReplaceTopN(context.Background(), input))

	// Caller's slice must NOT be mutated
	assert.Equal(t, "full content A", input[0].Content)
	assert.Equal(t, "full content B", input[1].Content)

	// Redis cached JSON must have stripped Content
	var cached []domain.Article
	require.NoError(t, json.Unmarshal(storedPayload, &cached))
	require.Len(t, cached, 2)
	assert.Equal(t, "", cached[0].Content)
	assert.Equal(t, "", cached[1].Content)

	// Concurrent ReplaceTopN and GetTopN must not race
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = repo.ReplaceTopN(context.Background(), input)
		}()
		go func() {
			defer wg.Done()
			got, err := repo.GetTopN(context.Background())
			if err == nil {
				for _, a := range got {
					_ = a.Content
				}
			}
		}()
	}
	wg.Wait()
}
