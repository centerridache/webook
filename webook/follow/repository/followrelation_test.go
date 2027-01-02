package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/follow/domain"
	"github.com/webook-project/webook/webook/follow/repository/dao"
)

type stubFollowDAO struct {
	dao.FollowRelationDao
	createChanged bool
	updateChanged bool
}

func (s *stubFollowDAO) CreateFollowRelation(_ context.Context, _ dao.FollowRelation) (bool, error) {
	return s.createChanged, nil
}

func (s *stubFollowDAO) UpdateStatus(_ context.Context, _, _ int64, _ uint8) (bool, error) {
	return s.updateChanged, nil
}

type spyFollowCache struct {
	followCalls       int
	cancelFollowCalls int
}

func (s *spyFollowCache) StaticsInfo(_ context.Context, _ int64) (domain.FollowStatics, error) {
	return domain.FollowStatics{}, nil
}

func (s *spyFollowCache) SetStaticsInfo(_ context.Context, _ int64, _ domain.FollowStatics) error {
	return nil
}

func (s *spyFollowCache) Follow(_ context.Context, _, _ int64) error {
	s.followCalls++
	return nil
}

func (s *spyFollowCache) CancelFollow(_ context.Context, _, _ int64) error {
	s.cancelFollowCalls++
	return nil
}

func TestCachedRelationRepository_NoCounterDriftOnRepeatOps(t *testing.T) {
	d := &stubFollowDAO{createChanged: false, updateChanged: false}
	c := &spyFollowCache{}
	repo := NewFollowRelationRepository(d, c, nil)

	require.NoError(t, repo.AddFollowRelation(context.Background(), domain.FollowRelation{Follower: 1, Followee: 2}))
	assert.Equal(t, 0, c.followCalls)

	require.NoError(t, repo.InactiveFollowRelation(context.Background(), 1, 2))
	assert.Equal(t, 0, c.cancelFollowCalls)

	d.createChanged = true
	d.updateChanged = true
	require.NoError(t, repo.AddFollowRelation(context.Background(), domain.FollowRelation{Follower: 1, Followee: 2}))
	assert.Equal(t, 1, c.followCalls)

	require.NoError(t, repo.InactiveFollowRelation(context.Background(), 1, 2))
	assert.Equal(t, 1, c.cancelFollowCalls)
}
