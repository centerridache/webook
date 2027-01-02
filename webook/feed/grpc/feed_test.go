package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	"github.com/webook-project/webook/webook/feed/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type spyFeedSvc struct {
	gotLimit int64
}

func (s *spyFeedSvc) CreateFeedEvent(_ context.Context, _ domain.FeedEvent) error {
	return nil
}

func (s *spyFeedSvc) GetFeedEventList(_ context.Context, _, _, limit int64) ([]domain.FeedEvent, error) {
	s.gotLimit = limit
	return nil, nil
}

func TestFeedEventGrpcSvc_NilEventAndLimitClamp(t *testing.T) {
	svc := &spyFeedSvc{}
	srv := NewFeedEventGrpcSvc(svc)

	_, err := srv.CreateFeedEvent(context.Background(), &feedv1.CreateFeedEventRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = srv.FindFeedEvents(context.Background(), &feedv1.FindFeedEventsRequest{Uid: 1, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, int64(20), svc.gotLimit)

	_, err = srv.FindFeedEvents(context.Background(), &feedv1.FindFeedEventsRequest{Uid: 1, Limit: -10})
	require.NoError(t, err)
	assert.Equal(t, int64(20), svc.gotLimit)

	_, err = srv.FindFeedEvents(context.Background(), &feedv1.FindFeedEventsRequest{Uid: 1, Limit: 9999})
	require.NoError(t, err)
	assert.Equal(t, int64(200), svc.gotLimit)

	_, err = srv.FindFeedEvents(context.Background(), &feedv1.FindFeedEventsRequest{Uid: 1, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(50), svc.gotLimit)
}
