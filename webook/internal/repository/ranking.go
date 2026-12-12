package repository

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/repository/dao/article"
	"gorm.io/gorm"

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
	db    *gorm.DB
}

func (c *CachedRankingRepository) GetTopN(ctx context.Context) ([]domain.Article, error) {
	ranked, err := c.cachedTopN(ctx)
	if err != nil || len(ranked) == 0 {
		return nil, err
	}
	// A cached ranking is only a list of candidates. Recheck visibility even on fallback.
	ids := make([]int64, len(ranked))
	for i, a := range ranked {
		ids[i] = a.Id
	}
	var rows []article.PublishedArticle
	if err := article.PublishedSummaries(ctx, c.db).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[int64]article.PublishedArticle, len(rows))
	for _, a := range rows {
		byID[a.Id] = a
	}
	result := make([]domain.Article, 0, len(rows))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			result = append(result, domain.Article{Id: id, Title: a.Title, Content: a.Content, Author: domain.Author{Id: a.AuthorId},
				Status: domain.ArticleStatus(a.Status), Ctime: time.UnixMilli(a.Ctime), Utime: time.UnixMilli(a.Utime)})
		}
	}
	return result, nil
}

func (c *CachedRankingRepository) cachedTopN(ctx context.Context) ([]domain.Article, error) {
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
	local *cache.RankingLocalCache, db *gorm.DB,
) RankingRepository {
	return &CachedRankingRepository{redis: redis, local: local, db: db}
}

func (c *CachedRankingRepository) ReplaceTopN(ctx context.Context,
	arts []domain.Article) error {
	entries := make([]domain.Article, len(arts))
	for i, a := range arts {
		entries[i].Id = a.Id
	}
	if err := c.redis.Set(ctx, entries); err != nil {
		return err
	}
	return c.local.Set(ctx, entries)
}
