package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	accountv1 "github.com/webook-project/webook/webook/api/proto/gen/account/v1"
	pmtv1 "github.com/webook-project/webook/webook/api/proto/gen/payment/v1"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/reward/domain"
	"google.golang.org/grpc"
)

type fakeRewardRepo struct {
	cachedURL    domain.CodeURL
	cacheErr     error
	storedURL    domain.CodeURL
	deletedCache bool
	deletedFor   domain.Reward
	createdID    int64
	reward       domain.Reward
	updatedRid   int64
	updatedStat  domain.RewardStatus
	updateErr    error
}

func (f *fakeRewardRepo) CreateReward(ctx context.Context, reward domain.Reward) (int64, error) {
	f.reward = reward
	f.reward.Id = f.createdID
	return f.createdID, nil
}

func (f *fakeRewardRepo) GetReward(ctx context.Context, rid int64) (domain.Reward, error) {
	return f.reward, nil
}

func (f *fakeRewardRepo) GetCachedCodeURL(ctx context.Context, r domain.Reward) (domain.CodeURL, error) {
	if f.cacheErr != nil {
		return domain.CodeURL{}, f.cacheErr
	}
	return f.cachedURL, nil
}

func (f *fakeRewardRepo) CachedCodeURL(ctx context.Context, cu domain.CodeURL, r domain.Reward) error {
	f.storedURL = cu
	return nil
}

func (f *fakeRewardRepo) DeleteCachedCodeURL(ctx context.Context, r domain.Reward) error {
	f.deletedCache = true
	f.deletedFor = r
	return nil
}

func (f *fakeRewardRepo) UpdateStatus(ctx context.Context, rid int64, status domain.RewardStatus) error {
	f.updatedRid = rid
	f.updatedStat = status
	return f.updateErr
}

type fakePaymentClient struct {
	prepayResp *pmtv1.NativePrePayResponse
	prepayErr  error
	getResp    *pmtv1.GetPaymentResponse
	getErr     error
}

func (f *fakePaymentClient) NativePrePay(ctx context.Context, in *pmtv1.PrePayRequest, opts ...grpc.CallOption) (*pmtv1.NativePrePayResponse, error) {
	return f.prepayResp, f.prepayErr
}

func (f *fakePaymentClient) GetPayment(ctx context.Context, in *pmtv1.GetPaymentRequest, opts ...grpc.CallOption) (*pmtv1.GetPaymentResponse, error) {
	return f.getResp, f.getErr
}

type fakeAccountClient struct {
	calls []*accountv1.CreditRequest
	err   error
}

func (f *fakeAccountClient) Credit(ctx context.Context, in *accountv1.CreditRequest, opts ...grpc.CallOption) (*accountv1.CreditResponse, error) {
	f.calls = append(f.calls, in)
	return &accountv1.CreditResponse{}, f.err
}

func TestWechatNativeRewardService_PreReward(t *testing.T) {
	t.Run("cache hit", func(t *testing.T) {
		repo := &fakeRewardRepo{
			cachedURL: domain.CodeURL{Rid: 11, URL: "weixin://cached"},
		}
		svc := NewWechatNativeRewardService(&fakePaymentClient{}, repo, logger.NewNoOpLogger(), &fakeAccountClient{})
		cu, err := svc.PreReward(context.Background(), domain.Reward{Uid: 1, Amt: 100})
		require.NoError(t, err)
		assert.Equal(t, domain.CodeURL{Rid: 11, URL: "weixin://cached"}, cu)
	})

	t.Run("cache miss creates reward and caches code URL", func(t *testing.T) {
		repo := &fakeRewardRepo{
			cacheErr:  errors.New("cache miss"),
			createdID: 88,
		}
		pmtCli := &fakePaymentClient{
			prepayResp: &pmtv1.NativePrePayResponse{CodeUrl: "weixin://fresh"},
		}
		svc := NewWechatNativeRewardService(pmtCli, repo, logger.NewNoOpLogger(), &fakeAccountClient{})
		cu, err := svc.PreReward(context.Background(), domain.Reward{
			Uid: 1001,
			Target: domain.Target{
				Biz:     "article",
				BizId:   5,
				BizName: "Test Article",
				Uid:     2002,
			},
			Amt: 200,
		})
		require.NoError(t, err)
		assert.Equal(t, domain.CodeURL{Rid: 88, URL: "weixin://fresh"}, cu)
		assert.Equal(t, cu, repo.storedURL)
	})
}

func TestWechatNativeRewardService_UpdateReward_CreditsAuthorAndSystem(t *testing.T) {
	repo := &fakeRewardRepo{
		reward: domain.Reward{
			Id:  123,
			Uid: 1001, // tipper
			Target: domain.Target{
				Biz:   "article",
				BizId: 55,
				Uid:   2002, // author
			},
			Amt:    105, // integer 10% = 10, author = 95
			Status: domain.RewardStatusPayed,
		},
	}
	acli := &fakeAccountClient{}
	svc := NewWechatNativeRewardService(&fakePaymentClient{}, repo, logger.NewNoOpLogger(), acli)

	err := svc.UpdateReward(context.Background(), "reward-123", domain.RewardStatusPayed)
	require.NoError(t, err)
	assert.Equal(t, int64(123), repo.updatedRid)
	assert.Equal(t, domain.RewardStatus(domain.RewardStatusPayed), repo.updatedStat)
	assert.True(t, repo.deletedCache)

	require.Len(t, acli.calls, 1)
	req := acli.calls[0]
	assert.Equal(t, "reward", req.Biz)
	assert.Equal(t, int64(123), req.BizId)
	require.Len(t, req.Items, 2)

	// Platform commission: 10% integer division, AccountTypeSystem
	assert.Equal(t, accountv1.AccountType_AccountTypeSystem, req.Items[0].AccountType)
	assert.Equal(t, int64(10), req.Items[0].Amt)
	assert.Equal(t, "CNY", req.Items[0].Currency)

	// Author share: 90% remainder, credited to Target.Uid (NOT tipper Uid)
	assert.Equal(t, int64(2002), req.Items[1].Uid)
	assert.Equal(t, int64(2002), req.Items[1].Account)
	assert.Equal(t, accountv1.AccountType_AccountTypeReward, req.Items[1].AccountType)
	assert.Equal(t, int64(95), req.Items[1].Amt)
	assert.Equal(t, "CNY", req.Items[1].Currency)
}

func TestWechatNativeRewardService_UpdateReward_FailedDeletesCacheWithoutCredit(t *testing.T) {
	repo := &fakeRewardRepo{
		reward: domain.Reward{
			Id:  124,
			Uid: 1001,
			Target: domain.Target{
				Biz:   "article",
				BizId: 55,
				Uid:   2002,
			},
			Amt: 100,
		},
	}
	acli := &fakeAccountClient{}
	svc := NewWechatNativeRewardService(&fakePaymentClient{}, repo, logger.NewNoOpLogger(), acli)

	err := svc.UpdateReward(context.Background(), "reward-124", domain.RewardStatusFailed)
	require.NoError(t, err)
	assert.True(t, repo.deletedCache)
	assert.Empty(t, acli.calls)
}

func TestWechatNativeRewardService_GetReward_SlowPathCreditsAccount(t *testing.T) {
	repo := &fakeRewardRepo{
		reward: domain.Reward{
			Id:  77,
			Uid: 1001,
			Target: domain.Target{
				Biz:   "article",
				BizId: 12,
				Uid:   2002,
			},
			Amt:    1000,
			Status: domain.RewardStatusInit,
		},
	}
	pmtCli := &fakePaymentClient{
		getResp: &pmtv1.GetPaymentResponse{
			Status: pmtv1.PaymentStatus_PaymentStatusSuccess,
		},
	}
	acli := &fakeAccountClient{}
	svc := NewWechatNativeRewardService(pmtCli, repo, logger.NewNoOpLogger(), acli)

	got, err := svc.GetReward(context.Background(), 77, 1001)
	require.NoError(t, err)
	assert.Equal(t, domain.RewardStatus(domain.RewardStatusPayed), got.Status)
	assert.Equal(t, domain.RewardStatus(domain.RewardStatusPayed), repo.updatedStat)
	assert.True(t, repo.deletedCache)
	require.Len(t, acli.calls, 1)
	assert.Equal(t, int64(100), acli.calls[0].Items[0].Amt)
	assert.Equal(t, int64(900), acli.calls[0].Items[1].Amt)
	assert.Equal(t, int64(2002), acli.calls[0].Items[1].Uid)
}

func TestWechatNativeRewardService_toRid_Malformed(t *testing.T) {
	svc := &WechatNativeRewardService{}

	rid, err := svc.toRid("reward-42")
	require.NoError(t, err)
	assert.Equal(t, int64(42), rid)

	for _, bad := range []string{"", "42", "other-42", "reward-", "reward-abc", "reward-1-2"} {
		_, err := svc.toRid(bad)
		assert.Error(t, err, "expected error for input %q", bad)
	}
}
