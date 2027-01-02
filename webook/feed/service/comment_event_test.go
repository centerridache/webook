package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/repository"
)

type spyCommentFeedRepo struct {
	repository.FeedEventRepo
	pushed       []domain.FeedEvent
	findTyp      string
	findUID      int64
	findTS       int64
	findLimit    int64
	findResp     []domain.FeedEvent
	createErr    error
	findErr      error
}

func (s *spyCommentFeedRepo) CreatePushEvents(_ context.Context, events []domain.FeedEvent) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.pushed = append(s.pushed, events...)
	return nil
}

func (s *spyCommentFeedRepo) FindPushEventsWithTyp(_ context.Context, typ string, uid, timestamp, limit int64) ([]domain.FeedEvent, error) {
	s.findTyp = typ
	s.findUID = uid
	s.findTS = timestamp
	s.findLimit = limit
	return s.findResp, s.findErr
}

func TestCommentEventHandler_CreateAndFind(t *testing.T) {
	ctx := context.Background()
	repo := &spyCommentFeedRepo{}
	h := NewCommentEventHandler(repo)

	ext := domain.ExtendFields{
		"recipient": "88",
		"commenter": "12",
		"bizId":     "501",
		"biz":       "article",
		"title":     "微服务实战",
		"snippet":   "写得真棒！",
		"is_reply":  "true",
	}
	require.NoError(t, h.CreateFeedEvent(ctx, ext))
	require.Len(t, repo.pushed, 1)
	assert.Equal(t, int64(88), repo.pushed[0].Uid)
	assert.Equal(t, CommentEventName, repo.pushed[0].Type)
	assert.False(t, repo.pushed[0].Ctime.IsZero())
	assert.Equal(t, ext, repo.pushed[0].Ext)

	repo.findResp = repo.pushed
	events, err := h.FindFeedEvents(ctx, 88, 1700000000, 15)
	require.NoError(t, err)
	assert.Equal(t, CommentEventName, repo.findTyp)
	assert.Equal(t, int64(88), repo.findUID)
	assert.Equal(t, int64(1700000000), repo.findTS)
	assert.Equal(t, int64(15), repo.findLimit)
	assert.Len(t, events, 1)
}

func TestCommentEventHandler_CreateFeedEvent_InvalidRecipient(t *testing.T) {
	ctx := context.Background()
	repo := &spyCommentFeedRepo{}
	h := NewCommentEventHandler(repo)

	require.Error(t, h.CreateFeedEvent(ctx, domain.ExtendFields{}))
	require.Error(t, h.CreateFeedEvent(ctx, domain.ExtendFields{"recipient": "abc"}))
	require.Error(t, h.CreateFeedEvent(ctx, domain.ExtendFields{"recipient": "0"}))
	require.Error(t, h.CreateFeedEvent(ctx, domain.ExtendFields{"recipient": "-5"}))
	assert.Empty(t, repo.pushed)
}
