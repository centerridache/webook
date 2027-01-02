package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/repository"
)

type spyFeedHandler struct {
	gotLimit int64
}

func (s *spyFeedHandler) CreateFeedEvent(_ context.Context, _ domain.ExtendFields) error {
	return nil
}

func (s *spyFeedHandler) FindFeedEvents(_ context.Context, _, _, limit int64) ([]domain.FeedEvent, error) {
	s.gotLimit = limit
	return nil, nil
}

type spyFeedRepo struct {
	repository.FeedEventRepo
	gotPushLimit int64
}

func (s *spyFeedRepo) FindPushEventsWithTyp(_ context.Context, _ string, _, _, limit int64) ([]domain.FeedEvent, error) {
	s.gotPushLimit = limit
	return nil, nil
}

func TestFeedService_ClampLimit(t *testing.T) {
	h := &spyFeedHandler{}
	svc := NewFeedService(nil, map[string]Handler{"test": h})

	_, err := svc.GetFeedEventList(context.Background(), 1, 0, -5)
	require.NoError(t, err)
	assert.Equal(t, int64(20), h.gotLimit)

	_, err = svc.GetFeedEventList(context.Background(), 1, 0, 500)
	require.NoError(t, err)
	assert.Equal(t, int64(200), h.gotLimit)

	repo := &spyFeedRepo{}
	artH := NewArticleEventHandler(repo, nil)
	_, err = artH.FindFeedEvents(context.Background(), 1, 0, -1)
	require.NoError(t, err)
	assert.Equal(t, int64(20), repo.gotPushLimit)

	_, err = artH.FindFeedEvents(context.Background(), 1, 0, 999)
	require.NoError(t, err)
	assert.Equal(t, int64(200), repo.gotPushLimit)
}
