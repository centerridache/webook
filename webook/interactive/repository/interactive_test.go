package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/interactive/repository/cache"
	"github.com/webook-project/webook/webook/interactive/repository/dao"
)

type stubInteractiveDAO struct {
	dao.InteractiveDAO
	insertLikeChanged   bool
	deleteLikeChanged   bool
	deleteCollectChange bool
}

func (s *stubInteractiveDAO) InsertLikeInfo(_ context.Context, _ string, _, _ int64) (bool, error) {
	return s.insertLikeChanged, nil
}

func (s *stubInteractiveDAO) DeleteLikeInfo(_ context.Context, _ string, _, _ int64) (bool, error) {
	return s.deleteLikeChanged, nil
}

func (s *stubInteractiveDAO) DeleteCollectionBiz(_ context.Context, _ string, _, _ int64) (bool, error) {
	return s.deleteCollectChange, nil
}

func (s *stubInteractiveDAO) BatchIncrReadCnt(_ context.Context, _ []string, _ []int64) error {
	return nil
}

type spyInteractiveCache struct {
	cache.InteractiveCache
	incrLikeCalls    int
	decrLikeCalls    int
	decrCollectCalls int
	incrReadBizIds   []int64
}

func (s *spyInteractiveCache) IncrLikeCntIfPresent(_ context.Context, _ string, _ int64) error {
	s.incrLikeCalls++
	return nil
}

func (s *spyInteractiveCache) IncrRankingIfPresent(_ context.Context, _ string, _ int64) error {
	return nil
}

func (s *spyInteractiveCache) DecrLikeCntIfPresent(_ context.Context, _ string, _ int64) error {
	s.decrLikeCalls++
	return nil
}

func (s *spyInteractiveCache) DecrCollectCntIfPresent(_ context.Context, _ string, _ int64) error {
	s.decrCollectCalls++
	return nil
}

func (s *spyInteractiveCache) IncrReadCntIfPresent(_ context.Context, _ string, bizId int64) error {
	s.incrReadBizIds = append(s.incrReadBizIds, bizId)
	return nil
}

func TestCachedReadCntRepository_IdempotentCacheUpdatesAndBatchRead(t *testing.T) {
	d := &stubInteractiveDAO{
		insertLikeChanged:   false,
		deleteLikeChanged:   false,
		deleteCollectChange: false,
	}
	c := &spyInteractiveCache{}
	repo := NewCachedInteractiveRepository(d, c, nil)

	// No DB state transition => cache must NOT be touched
	require.NoError(t, repo.IncrLike(context.Background(), "article", 1, 10))
	require.NoError(t, repo.DecrLike(context.Background(), "article", 1, 10))
	require.NoError(t, repo.RemoveCollectionItem(context.Background(), "article", 1, 10))
	assert.Equal(t, 0, c.incrLikeCalls)
	assert.Equal(t, 0, c.decrLikeCalls)
	assert.Equal(t, 0, c.decrCollectCalls)

	// BatchIncrReadCnt updates Redis cache best-effort
	require.NoError(t, repo.BatchIncrReadCnt(context.Background(), []string{"article", "article"}, []int64{101, 102}))
	assert.Equal(t, []int64{101, 102}, c.incrReadBizIds)
}
