package cache

import (
	"context"
	"fmt"
	"testing"

	"github.com/webook-project/webook/webook/interactive/domain"
	cache2 "github.com/webook-project/webook/webook/interactive/repository/cache"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func TestCache_Set(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
	})
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skip("本地未启动 Redis，跳过集成缓存测试:", err)
	}
	cacheService := cache2.NewRedisInteractiveCache(client)
	biz := "article"
	// 测试没有该元素会自动创建
	cacheService.SetRankingScore(context.Background(), biz, 101, 10)
	cacheService.SetRankingScore(context.Background(), biz, 99, 12)
	cacheService.SetRankingScore(context.Background(), biz, 100, 11)
	cacheService.SetRankingScore(context.Background(), biz, 89, 13)
	//  如果排名数据不存在更新到缓存，如果更新过就+1
	cacheService.SetRankingScore(context.Background(), biz, 89, 13)
	//  测试排名数据+1
	cacheService.IncrRankingIfPresent(context.Background(), biz, 89)
	err := cacheService.IncrRankingIfPresent(context.Background(), biz, 11)
	assert.Equal(t, cache2.RankingUpdateErr, err)
	// 获取排名数据
	val, err := cacheService.LikeTop(context.Background(), biz)
	assert.Equal(t, []domain.Interactive{
		{
			Biz:     biz,
			BizID:   89,
			LikeCnt: 15,
		},
		{
			Biz:     biz,
			BizID:   99,
			LikeCnt: 12,
		},
		{
			Biz:     biz,
			BizID:   100,
			LikeCnt: 11,
		},
		{
			Biz:     biz,
			BizID:   101,
			LikeCnt: 10,
		},
	}, val)
	key := fmt.Sprintf("top_100_%s", biz)
	// 删除
	client.Del(context.Background(), key).Result()
}
