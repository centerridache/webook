package service

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	intrmocks "github.com/webook-project/webook/webook/api/proto/gen/intr/v1/mocks"
	"github.com/webook-project/webook/webook/internal/domain"
	event "github.com/webook-project/webook/webook/internal/events/article"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/repository/article"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	"go.uber.org/mock/gomock"
)

type readRepo struct{ article.ArticleRepository }

func (readRepo) GetPublishedById(context.Context, int64) (domain.Article, error) {
	return domain.Article{Id: 1}, nil
}

type readProducer struct {
	event.Producer
	done chan struct{}
}

func (p readProducer) ProduceReadEvent(context.Context, event.ReadEvent) error {
	p.done <- struct{}{}
	return nil
}

func TestFeedReadDoesNotLeak(t *testing.T) {
	p := readProducer{done: make(chan struct{}, 64)}
	svc := NewArticleService(readRepo{}, nil, p)
	baseline := runtime.NumGoroutine()
	for i := 0; i < 64; i++ {
		_, err := svc.GetPublishedById(context.Background(), 1, 2)
		require.NoError(t, err)
	}
	require.Eventually(t, func() bool { return len(p.done) == 64 && runtime.NumGoroutine() < baseline+8 }, 2*time.Second, 10*time.Millisecond)
}

type failingRankStore struct {
	repository.RankingRepository
	err error
	got []domain.Article
}

func (s *failingRankStore) ReplaceTopN(_ context.Context, a []domain.Article) error {
	s.got = a
	return s.err
}

func TestFeedRankingBoundary(t *testing.T) {
	ctrl := gomock.NewController(t)
	arts := svcmocks.NewMockArticleService(ctrl)
	intr := intrmocks.NewMockInteractiveServiceClient(ctrl)
	store := &failingRankStore{err: errors.New("cache unavailable")}
	svc := NewBatchRankingService(arts, store, intr).(*BatchRankingService)
	now := time.Now()
	require.Zero(t, svc.scoreFunc(now, 0))
	arts.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, 100).Return([]domain.Article{{Id: 1, Utime: now}, {Id: 2, Utime: now.Add(-8 * 24 * time.Hour)}}, nil)
	intr.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{Biz: "article", Ids: []int64{1}}).Return(&intrv1.GetByIdsResponse{}, nil)
	require.ErrorIs(t, svc.TopN(context.Background()), store.err)
	require.Len(t, store.got, 1)
	require.EqualValues(t, 1, store.got[0].Id)
}
