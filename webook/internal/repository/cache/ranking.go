package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/redis/go-redis/v9"
)

type RankingCache interface {
	Set(ctx context.Context, arts []domain.Article) error
	Get(ctx context.Context) ([]domain.Article, error)
}

type RankingRedisCache struct {
	client redis.Cmdable
	key    string
}

func NewRedisRankingCache(c redis.Cmdable) *RankingRedisCache {
	return &RankingRedisCache{
		client: c,
		key:    "RankingCache",
	}
}

func (r *RankingRedisCache) Set(ctx context.Context,
	arts []domain.Article) error {
	copied := make([]domain.Article, len(arts))
	copy(copied, arts)
	for i := range copied {
		copied[i].Content = ""
	}
	val, err := json.Marshal(&copied)
	if err != nil {
		return err
	}
	// 过期时间要长一点，最好是超过计算热榜的时间（包含重试的时间
	// 甚至可以永不过期，
	return r.client.Set(ctx, r.key, val, time.Minute*10).Err()

}
func (r *RankingRedisCache) Get(ctx context.Context) ([]domain.Article, error) {
	data, err := r.client.Get(ctx, r.key).Bytes()
	if err != nil {
		return nil, err
	}
	var res []domain.Article
	err = json.Unmarshal(data, &res)
	return res, err
}
