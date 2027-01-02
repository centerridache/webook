package job

import (
	"context"
	"testing"
	"time"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/payment/domain"
	"github.com/webook-project/webook/webook/pkg/logger"
)

type mutatingSyncPaymentSvc struct {
	rows   []domain.Payment
	synced []string
}

func (m *mutatingSyncPaymentSvc) FindExpiredPaymentByID(ctx context.Context, lastID int64, limit int, t time.Time) ([]domain.Payment, error) {
	res := make([]domain.Payment, 0, limit)
	for _, r := range m.rows {
		if r.Status == domain.PaymentStatusInit && r.Id > lastID {
			res = append(res, r)
			if len(res) == limit {
				break
			}
		}
	}
	return res, nil
}

func (m *mutatingSyncPaymentSvc) SyncWechatInfo(ctx context.Context, bizTradeNO string) error {
	m.synced = append(m.synced, bizTradeNO)
	// Mutate status out of PaymentStatusInit (simulating DB update during sync)
	for i := range m.rows {
		if m.rows[i].BizTradeNO == bizTradeNO {
			m.rows[i].Status = domain.PaymentStatusFailed
		}
	}
	return nil
}

type fakeLock struct {
	unlocked bool
}

func (f *fakeLock) Unlock(ctx context.Context) error {
	f.unlocked = true
	return nil
}

type fakeLocker struct {
	lock *fakeLock
	err  error
	used bool
}

func (f *fakeLocker) TryLock(ctx context.Context, key string, expiration time.Duration) (DistributedLock, error) {
	f.used = true
	if f.err != nil {
		return nil, f.err
	}
	return f.lock, nil
}

func TestSyncWechatOrderJob_KeysetPaginationNoSkippedRows(t *testing.T) {
	svc := &mutatingSyncPaymentSvc{
		rows: []domain.Payment{
			{Id: 1, BizTradeNO: "reward-1", Status: domain.PaymentStatusInit},
			{Id: 2, BizTradeNO: "reward-2", Status: domain.PaymentStatusInit},
			{Id: 3, BizTradeNO: "reward-3", Status: domain.PaymentStatusInit},
			{Id: 4, BizTradeNO: "reward-4", Status: domain.PaymentStatusInit},
			{Id: 5, BizTradeNO: "reward-5", Status: domain.PaymentStatusInit},
		},
	}
	lock := &fakeLock{}
	locker := &fakeLocker{lock: lock}

	j := NewSyncWechatOrderJob(svc, logger.NewNoOpLogger(), WithBatchLimit(2), WithLocker(locker))
	require.NoError(t, j.Run())

	assert.Equal(t, []string{"reward-1", "reward-2", "reward-3", "reward-4", "reward-5"}, svc.synced)
	assert.True(t, locker.used)
	assert.True(t, lock.unlocked)
}

func TestSyncWechatOrderJob_SkipsWhenLockHeld(t *testing.T) {
	svc := &mutatingSyncPaymentSvc{
		rows: []domain.Payment{
			{Id: 1, BizTradeNO: "reward-1", Status: domain.PaymentStatusInit},
		},
	}
	locker := &fakeLocker{err: rlock.ErrFailedToPreemptLock}

	j := NewSyncWechatOrderJob(svc, logger.NewNoOpLogger(), WithLocker(locker))
	require.NoError(t, j.Run())
	assert.Empty(t, svc.synced)
}
