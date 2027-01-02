package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/account/domain"
)

type fakeAccountRepo struct {
	called bool
	got    domain.Credit
}

func (f *fakeAccountRepo) AddCredit(ctx context.Context, c domain.Credit) error {
	f.called = true
	f.got = c
	return nil
}

func TestAccountService_Credit_Validation(t *testing.T) {
	t.Run("empty items fails fast", func(t *testing.T) {
		repo := &fakeAccountRepo{}
		svc := NewAccountService(repo)
		err := svc.Credit(context.Background(), domain.Credit{Biz: "reward", BizId: 1})
		require.ErrorIs(t, err, ErrInvalidCredit)
		assert.False(t, repo.called)
	})

	t.Run("negative amount fails fast", func(t *testing.T) {
		repo := &fakeAccountRepo{}
		svc := NewAccountService(repo)
		err := svc.Credit(context.Background(), domain.Credit{
			Biz:   "reward",
			BizId: 1,
			Items: []domain.CreditItem{
				{Uid: 1, Account: 1, Amt: -10, Currency: "CNY"},
			},
		})
		require.ErrorIs(t, err, ErrInvalidCredit)
		assert.False(t, repo.called)
	})

	t.Run("valid credit succeeds", func(t *testing.T) {
		repo := &fakeAccountRepo{}
		svc := NewAccountService(repo)
		err := svc.Credit(context.Background(), domain.Credit{
			Biz:   "reward",
			BizId: 1,
			Items: []domain.CreditItem{
				{Uid: 1, Account: 1, Amt: 0, Currency: "CNY"},
				{Uid: 2, Account: 2, Amt: 100, Currency: "CNY"},
			},
		})
		require.NoError(t, err)
		assert.True(t, repo.called)
	})
}
