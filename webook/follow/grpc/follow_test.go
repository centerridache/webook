package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	"github.com/webook-project/webook/webook/follow/domain"
	"github.com/webook-project/webook/webook/follow/service"
)

type spyFollowSvc struct {
	service.FollowRelationService
	gotID     int64
	gotOffset int64
	gotLimit  int64
}

func (s *spyFollowSvc) GetFollowee(_ context.Context, follower, offset, limit int64) ([]domain.FollowRelation, error) {
	s.gotID = follower
	s.gotOffset = offset
	s.gotLimit = limit
	return []domain.FollowRelation{{Follower: follower, Followee: 9}}, nil
}

func (s *spyFollowSvc) GetFollower(_ context.Context, followee, offset, limit int64) ([]domain.FollowRelation, error) {
	s.gotID = followee
	s.gotOffset = offset
	s.gotLimit = limit
	return []domain.FollowRelation{{Follower: 9, Followee: followee}}, nil
}

func TestFollowServiceServer_Pagination(t *testing.T) {
	tests := []struct {
		name       string
		req        *followv1.GetFolloweeRequest
		wantOffset int64
		wantLimit  int64
	}{
		{
			name:       "respects request offset and limit",
			req:        &followv1.GetFolloweeRequest{Follower: 10, Offset: 20, Limit: 50},
			wantOffset: 20,
			wantLimit:  50,
		},
		{
			name:       "default limit 100 and clamp negative offset",
			req:        &followv1.GetFolloweeRequest{Follower: 10, Offset: -5, Limit: 0},
			wantOffset: 0,
			wantLimit:  100,
		},
		{
			name:       "clamp limit above 500",
			req:        &followv1.GetFolloweeRequest{Follower: 10, Offset: 5, Limit: 2000},
			wantOffset: 5,
			wantLimit:  500,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &spyFollowSvc{}
			srv := NewFollowRelationServiceServer(svc)
			resp, err := srv.GetFollowee(context.Background(), tc.req)
			require.NoError(t, err)
			assert.Len(t, resp.GetFollowRelations(), 1)
			assert.Equal(t, tc.req.GetFollower(), svc.gotID)
			assert.Equal(t, tc.wantOffset, svc.gotOffset)
			assert.Equal(t, tc.wantLimit, svc.gotLimit)
		})
	}

	t.Run("GetFollower uses bounded limit 500", func(t *testing.T) {
		svc := &spyFollowSvc{}
		srv := NewFollowRelationServiceServer(svc)
		resp, err := srv.GetFollower(context.Background(), &followv1.GetFollowerRequest{Followee: 10})
		require.NoError(t, err)
		assert.Len(t, resp.GetFollowRelations(), 1)
		assert.Equal(t, int64(10), svc.gotID)
		assert.Equal(t, int64(0), svc.gotOffset)
		assert.Equal(t, int64(500), svc.gotLimit)
	})
}
