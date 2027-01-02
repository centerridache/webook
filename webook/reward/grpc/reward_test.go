package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	"github.com/webook-project/webook/webook/reward/domain"
)

type stubRewardService struct {
	gotReward domain.Reward
	codeURL   domain.CodeURL
	err       error
}

func (s *stubRewardService) PreReward(ctx context.Context, r domain.Reward) (domain.CodeURL, error) {
	s.gotReward = r
	return s.codeURL, s.err
}

func (s *stubRewardService) GetReward(ctx context.Context, rid, uid int64) (domain.Reward, error) {
	return domain.Reward{}, nil
}

func (s *stubRewardService) UpdateReward(ctx context.Context, bizTradeNO string, status domain.RewardStatus) error {
	return nil
}

func TestRewardServiceServer_PreReward_MapsTargetUid(t *testing.T) {
	svc := &stubRewardService{
		codeURL: domain.CodeURL{Rid: 42, URL: "weixin://wxpay/test"},
	}
	srv := NewRewardServiceServer(svc)
	resp, err := srv.PreReward(context.Background(), &rewardv1.PreRewardRequest{
		Biz:       "article",
		BizId:     101,
		BizName:   "Go Concurrency",
		Uid:       1001, // tipper
		TargetUid: 2002, // author
		Amt:       100,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(42), resp.Rid)
	assert.Equal(t, "weixin://wxpay/test", resp.CodeUrl)
	assert.Equal(t, int64(1001), svc.gotReward.Uid)
	assert.Equal(t, int64(2002), svc.gotReward.Target.Uid)
	assert.Equal(t, "article", svc.gotReward.Target.Biz)
	assert.Equal(t, int64(101), svc.gotReward.Target.BizId)
	assert.Equal(t, int64(100), svc.gotReward.Amt)
}
