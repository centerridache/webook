package repository

import (
	"context"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache"
)

type RankingRepository interface {
	ReplaceTopN(ctx context.Context, arts []domain.Article) error
	GetTopN(ctx context.Context) ([]domain.Article, error)
}

type CachedRankingRepository struct {
	redis *cache.RankingRedisCache
	local *cache.RankingLocalCache
}

func (c *CachedRankingRepository) GetTopN(ctx context.Context) ([]domain.Article, error) {
	data, err := c.local.Get(ctx)
	if err == nil {
		return data, err
	}
	data, err = c.redis.Get(ctx)
	if err == nil {
		c.local.Set(ctx, data)
		return data, nil
	}
	// redis 异常时兜底本地缓存（即便已过期，也比直接失败更稳）
	fallback, ferr := c.local.ForceGet(ctx)
	if ferr == nil && len(fallback) > 0 {
		return fallback, nil
	}
	return nil, err
}

func NewCachedRankingRepository(
	redis *cache.RankingRedisCache,
	local *cache.RankingLocalCache,
) RankingRepository {
	return &CachedRankingRepository{redis: redis, local: local}
}

func (c *CachedRankingRepository) ReplaceTopN(ctx context.Context,
	arts []domain.Article) error {
	cloned := make([]domain.Article, len(arts))
	copy(cloned, arts)
	for i := range cloned {
		cloned[i].Content = ""
	}
	_ = c.local.Set(ctx, cloned)
	return c.redis.Set(ctx, cloned)
}
