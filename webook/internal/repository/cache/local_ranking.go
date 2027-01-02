package cache

import (
	"context"
	"errors"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"go.uber.org/atomic"
)

type RankingLocalCache struct {
	topN       *atomic.Value
	ddl        *atomic.Value
	expiration time.Duration
}

func NewRankingLocalCache() *RankingLocalCache {
	return &RankingLocalCache{
		topN: &atomic.Value{},
		ddl:  &atomic.Value{},
		// 永不过期，或者时间很长，对齐到 redis的过期时间都可以
		expiration: 10 * time.Minute,
	}
}

func (r *RankingLocalCache) Set(ctx context.Context, arts []domain.Article) error {
	copied := make([]domain.Article, len(arts))
	copy(copied, arts)
	r.topN.Store(copied)
	ddl := time.Now().Add(r.expiration)
	r.ddl.Store(ddl)
	return nil
}

func (r *RankingLocalCache) Get(ctx context.Context) ([]domain.Article, error) {
	rawDDL := r.ddl.Load()
	rawArts := r.topN.Load()
	if rawDDL == nil || rawArts == nil {
		return nil, errors.New("本地缓存未初始化")
	}
	ddl, ok := rawDDL.(time.Time)
	if !ok {
		return nil, errors.New("本地缓存ddl类型错误")
	}
	arts, ok := rawArts.([]domain.Article)
	if !ok {
		return nil, errors.New("本地缓存内容类型错误")
	}
	if len(arts) == 0 || ddl.Before(time.Now()) {
		return nil, errors.New("本地缓存未命中")
	}
	return arts, nil
}

func (r *RankingLocalCache) ForceGet(ctx context.Context) ([]domain.Article, error) {
	rawArts := r.topN.Load()
	if rawArts == nil {
		return nil, errors.New("本地缓存未初始化")
	}
	arts, ok := rawArts.([]domain.Article)
	if !ok {
		return nil, errors.New("本地缓存内容类型错误")
	}
	return arts, nil
}
