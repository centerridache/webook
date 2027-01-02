package article

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	artdao "github.com/webook-project/webook/webook/internal/repository/dao/article"
	repomocks "github.com/webook-project/webook/webook/internal/repository/mocks"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
)

type stubArticleDAO struct {
	listRes   []artdao.Article
	pubRes    artdao.PublishedArticle
	syncID    int64
	syncErr   error
	pubErr    error
	listErr   error
}

func (s *stubArticleDAO) Insert(context.Context, artdao.Article) (int64, error) { return 0, nil }
func (s *stubArticleDAO) UpdateById(context.Context, artdao.Article) error       { return nil }
func (s *stubArticleDAO) Sync(context.Context, artdao.Article) (int64, error) {
	return s.syncID, s.syncErr
}
func (s *stubArticleDAO) SyncStatus(context.Context, int64, int64, uint8) error { return nil }
func (s *stubArticleDAO) GetByAuthor(context.Context, int64, int, int) ([]artdao.Article, error) {
	return s.listRes, s.listErr
}
func (s *stubArticleDAO) GetById(context.Context, int64) (artdao.Article, error) {
	return artdao.Article{}, nil
}
func (s *stubArticleDAO) GetPubById(context.Context, int64) (artdao.PublishedArticle, error) {
	return s.pubRes, s.pubErr
}
func (s *stubArticleDAO) ListPub(context.Context, time.Time, int, int) ([]artdao.Article, error) {
	return nil, nil
}

type spyArticleCache struct {
	mu               sync.Mutex
	getFirstPageCnt  int
	setFirstPageCnt  int
	setPubCnt        int
	delFirstPageCnt  int
	delPubCnt        int
	preCachedArticle *domain.Article
	preCacheCh       chan struct{}
	delPubCh         chan struct{}
}

func (s *spyArticleCache) GetFirstPage(context.Context, int64) ([]domain.Article, error) {
	s.mu.Lock()
	s.getFirstPageCnt++
	s.mu.Unlock()
	return nil, errors.New("miss")
}

func (s *spyArticleCache) SetFirstPage(_ context.Context, _ int64, arts []domain.Article) error {
	s.mu.Lock()
	s.setFirstPageCnt++
	s.mu.Unlock()
	// Simulate truncation on local copy only if implementation doesn't copy — wait: test checks repo's copy too
	return nil
}

func (s *spyArticleCache) DelFirstPage(context.Context, int64) error {
	s.mu.Lock()
	s.delFirstPageCnt++
	s.mu.Unlock()
	return nil
}

func (s *spyArticleCache) Set(_ context.Context, art domain.Article) error {
	s.mu.Lock()
	copied := art
	s.preCachedArticle = &copied
	s.mu.Unlock()
	if s.preCacheCh != nil {
		select {
		case s.preCacheCh <- struct{}{}:
		default:
		}
	}
	return nil
}

func (s *spyArticleCache) Get(context.Context, int64) (domain.Article, error) {
	return domain.Article{}, errors.New("miss")
}

func (s *spyArticleCache) SetPub(context.Context, domain.Article) error {
	s.mu.Lock()
	s.setPubCnt++
	s.mu.Unlock()
	return nil
}

func (s *spyArticleCache) GetPub(context.Context, int64) (domain.Article, error) {
	return domain.Article{}, errors.New("miss")
}

func (s *spyArticleCache) DelPub(context.Context, int64) error {
	s.mu.Lock()
	s.delPubCnt++
	s.mu.Unlock()
	if s.delPubCh != nil {
		select {
		case s.delPubCh <- struct{}{}:
		default:
		}
	}
	return nil
}

func TestCachedArticleRepository_List_OnlyCachesFirstPageAndPreservesContent(t *testing.T) {
	longContent := strings.Repeat("这是一段用于测试全文缓存的长文本内容。", 20)
	dao := &stubArticleDAO{
		listRes: []artdao.Article{
			{Id: 1, Title: "T1", Content: longContent, AuthorId: 7, Status: 2},
		},
	}

	// 1. offset > 0 must NOT touch first-page cache
	spy1 := &spyArticleCache{}
	repo1 := NewArticleRepository(dao, spy1, nil, &logger.NopLogger{})
	got1, err := repo1.List(context.Background(), 7, 20, 10)
	require.NoError(t, err)
	require.Len(t, got1, 1)
	time.Sleep(50 * time.Millisecond)
	spy1.mu.Lock()
	assert.Equal(t, 0, spy1.getFirstPageCnt)
	assert.Equal(t, 0, spy1.setFirstPageCnt)
	spy1.mu.Unlock()

	// 2. limit > 100 must NOT touch first-page cache
	spy2 := &spyArticleCache{}
	repo2 := NewArticleRepository(dao, spy2, nil, &logger.NopLogger{})
	_, err = repo2.List(context.Background(), 7, 0, 101)
	require.NoError(t, err)
	time.Sleep(50 * time.Millisecond)
	spy2.mu.Lock()
	assert.Equal(t, 0, spy2.getFirstPageCnt)
	assert.Equal(t, 0, spy2.setFirstPageCnt)
	spy2.mu.Unlock()

	// 3. offset == 0 && limit <= 100 caches first page and preCaches FULL content
	spy3 := &spyArticleCache{preCacheCh: make(chan struct{}, 1)}
	repo3 := NewArticleRepository(dao, spy3, nil, &logger.NopLogger{})
	got3, err := repo3.List(context.Background(), 7, 0, 20)
	require.NoError(t, err)
	assert.Equal(t, longContent, got3[0].Content)

	select {
	case <-spy3.preCacheCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for preCache")
	}
	spy3.mu.Lock()
	assert.Equal(t, 1, spy3.setFirstPageCnt)
	require.NotNil(t, spy3.preCachedArticle)
	assert.Equal(t, longContent, spy3.preCachedArticle.Content)
	spy3.mu.Unlock()
}

func TestCachedArticleRepository_GetPublishedById_And_Sync_SkipCacheOnUserLookupError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	userRepo := repomocks.NewMockUserRepository(ctrl)
	userRepo.EXPECT().FindById(gomock.Any(), int64(9)).Return(domain.User{}, errors.New("user db err")).Times(2)

	dao := &stubArticleDAO{
		pubRes: artdao.PublishedArticle{
			Id:       55,
			Title:    "Published Title",
			Content:  "Published Body",
			AuthorId: 9,
			Status:   2,
		},
		syncID: 55,
	}
	spy := &spyArticleCache{delPubCh: make(chan struct{}, 1)}
	repo := NewArticleRepository(dao, spy, userRepo, &logger.NopLogger{})

	// GetPublishedById: preserves Author.Id = 9 and skips SetPub
	art, err := repo.GetPublishedById(context.Background(), 55)
	require.NoError(t, err)
	assert.Equal(t, int64(9), art.Author.Id)
	assert.Equal(t, "", art.Author.Name)

	// Sync: deletes caches, fails user lookup, skips SetPub
	id, err := repo.Sync(context.Background(), domain.Article{
		Id:      55,
		Title:   "Published Title",
		Content: "Published Body",
		Author:  domain.Author{Id: 9},
		Status:  domain.ArticleStatusPublished,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(55), id)

	select {
	case <-spy.delPubCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Sync cache invalidation")
	}
	time.Sleep(50 * time.Millisecond)

	spy.mu.Lock()
	assert.Equal(t, 0, spy.setPubCnt, "SetPub must not be called when userRepo.FindById fails")
	assert.Equal(t, 1, spy.delFirstPageCnt)
	assert.Equal(t, 1, spy.delPubCnt)
	spy.mu.Unlock()
}
