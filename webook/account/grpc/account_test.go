package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/account/domain"
	accountv1 "github.com/webook-project/webook/webook/api/proto/gen/account/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAccountSvc struct {
	called bool
}

func (f *fakeAccountSvc) Credit(ctx context.Context, cr domain.Credit) error {
	f.called = true
	return nil
}

func TestAccountServiceServer_Credit_Validation(t *testing.T) {
	t.Run("nil request", func(t *testing.T) {
		svc := &fakeAccountSvc{}
		srv := NewAccountServiceServer(svc)
		_, err := srv.Credit(context.Background(), nil)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.False(t, svc.called)
	})

	t.Run("empty items", func(t *testing.T) {
		svc := &fakeAccountSvc{}
		srv := NewAccountServiceServer(svc)
		_, err := srv.Credit(context.Background(), &accountv1.CreditRequest{Biz: "reward", BizId: 1})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.False(t, svc.called)
	})

	t.Run("negative amount", func(t *testing.T) {
		svc := &fakeAccountSvc{}
		srv := NewAccountServiceServer(svc)
		_, err := srv.Credit(context.Background(), &accountv1.CreditRequest{
			Biz:   "reward",
			BizId: 1,
			Items: []*accountv1.CreditItem{{Amt: -5}},
		})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.False(t, svc.called)
	})

	t.Run("valid request", func(t *testing.T) {
		svc := &fakeAccountSvc{}
		srv := NewAccountServiceServer(svc)
		_, err := srv.Credit(context.Background(), &accountv1.CreditRequest{
			Biz:   "reward",
			BizId: 1,
			Items: []*accountv1.CreditItem{{Uid: 1, Account: 1, Amt: 100, Currency: "CNY"}},
		})
		require.NoError(t, err)
		assert.True(t, svc.called)
	})
}
