package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/reward/domain"
	"github.com/webook-project/webook/webook/reward/repository/dao"
)

type stubRewardDAO struct {
	reward dao.Reward
}

func (s *stubRewardDAO) Insert(ctx context.Context, r dao.Reward) (int64, error) {
	return 1, nil
}

func (s *stubRewardDAO) GetReward(ctx context.Context, rid int64) (dao.Reward, error) {
	return s.reward, nil
}

func (s *stubRewardDAO) UpdateStatus(ctx context.Context, rid int64, status uint8) error {
	return nil
}

type stubRewardCache struct {
	deleted domain.Reward
}

func (s *stubRewardCache) GetCachedCodeURL(ctx context.Context, r domain.Reward) (domain.CodeURL, error) {
	return domain.CodeURL{}, nil
}

func (s *stubRewardCache) CachedCodeURL(ctx context.Context, cu domain.CodeURL, r domain.Reward) error {
	return nil
}

func (s *stubRewardCache) DeleteCachedCodeURL(ctx context.Context, r domain.Reward) error {
	s.deleted = r
	return nil
}

func TestRewardRepository_GetReward_PreservesTargetUid(t *testing.T) {
	d := &stubRewardDAO{
		reward: dao.Reward{
			Id:        7,
			Biz:       "article",
			BizId:     99,
			BizName:   "Test",
			Uid:       111, // tipper
			TargetUid: 222, // author
			Amount:    500,
			Status:    uint8(domain.RewardStatusInit),
		},
	}
	c := &stubRewardCache{}
	repo := NewRewardRepository(d, c)

	got, err := repo.GetReward(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, int64(111), got.Uid)
	assert.Equal(t, int64(222), got.Target.Uid)
	assert.Equal(t, int64(500), got.Amt)

	require.NoError(t, repo.DeleteCachedCodeURL(context.Background(), got))
	assert.Equal(t, got, c.deleted)
}
