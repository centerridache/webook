package job

import (
	"context"
	"errors"
	"time"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/webook-project/webook/webook/payment/domain"
	"github.com/webook-project/webook/webook/pkg/logger"
)

type SyncPaymentService interface {
	FindExpiredPaymentByID(ctx context.Context, lastID int64, limit int, t time.Time) ([]domain.Payment, error)
	SyncWechatInfo(ctx context.Context, bizTradeNO string) error
}

type DistributedLock interface {
	Unlock(ctx context.Context) error
}

type DistributedLocker interface {
	TryLock(ctx context.Context, key string, expiration time.Duration) (DistributedLock, error)
}

type rlockAdapter struct {
	client *rlock.Client
}

func (a *rlockAdapter) TryLock(ctx context.Context, key string, expiration time.Duration) (DistributedLock, error) {
	return a.client.TryLock(ctx, key, expiration)
}

type SyncWechatOrderJob struct {
	svc        SyncPaymentService
	l          logger.LoggerV1
	locker     DistributedLocker
	lockKey    string
	lockExpiry time.Duration
	batchLimit int
}

type SyncWechatOrderJobOption func(*SyncWechatOrderJob)

func WithLockClient(client *rlock.Client) SyncWechatOrderJobOption {
	return func(j *SyncWechatOrderJob) {
		if client != nil {
			j.locker = &rlockAdapter{client: client}
		}
	}
}

func WithLocker(locker DistributedLocker) SyncWechatOrderJobOption {
	return func(j *SyncWechatOrderJob) {
		j.locker = locker
	}
}

func WithBatchLimit(limit int) SyncWechatOrderJobOption {
	return func(j *SyncWechatOrderJob) {
		if limit > 0 {
			j.batchLimit = limit
		}
	}
}

func NewSyncWechatOrderJob(svc SyncPaymentService, l logger.LoggerV1, opts ...SyncWechatOrderJobOption) *SyncWechatOrderJob {
	j := &SyncWechatOrderJob{
		svc:        svc,
		l:          l,
		lockKey:    "rlock:cron_job:sync_wechat_order_job",
		lockExpiry: time.Minute,
		batchLimit: 100,
	}
	for _, opt := range opts {
		opt(j)
	}
	return j
}

func (s *SyncWechatOrderJob) Name() string {
	return "sync_wechat_order_job"
}

// Run 间隔一分钟执行一次，采用基于 id 的 keyset 分页，避免状态变更导致的漏扫
func (s *SyncWechatOrderJob) Run() error {
	if s.locker != nil {
		key := s.lockKey
		if key == "" {
			key = "rlock:cron_job:sync_wechat_order_job"
		}
		expiry := s.lockExpiry
		if expiry <= 0 {
			expiry = time.Minute
		}
		lockCtx, lockCancel := context.WithTimeout(context.Background(), time.Second)
		lock, err := s.locker.TryLock(lockCtx, key, expiry)
		lockCancel()
		if err != nil {
			if errors.Is(err, rlock.ErrFailedToPreemptLock) {
				return nil
			}
			return err
		}
		defer func() {
			unlockCtx, unlockCancel := context.WithTimeout(context.Background(), time.Second)
			defer unlockCancel()
			if unlockErr := lock.Unlock(unlockCtx); unlockErr != nil && s.l != nil {
				s.l.Error("释放对账分布式锁失败", logger.Error(unlockErr))
			}
		}()
	}

	limit := s.batchLimit
	if limit <= 0 {
		limit = 100
	}
	var lastID int64
	// 三十分钟之前的订单我们就认为已经过期了。
	now := time.Now().Add(-time.Minute * 30)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*3)
		pmts, err := s.svc.FindExpiredPaymentByID(ctx, lastID, limit, now)
		cancel()
		if err != nil {
			return err
		}
		if len(pmts) == 0 {
			return nil
		}
		// 因为微信没有批量接口，所以我们这里也只能单个查询
		for _, pmt := range pmts {
			if pmt.Id > lastID {
				lastID = pmt.Id
			}
			// 单个重新设置超时
			ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			err = s.svc.SyncWechatInfo(ctx, pmt.BizTradeNO)
			if err != nil && s.l != nil {
				s.l.Error("同步微信支付信息失败",
					logger.String("trade_no", pmt.BizTradeNO),
					logger.Error(err))
			}
			cancel()
		}
		if len(pmts) < limit {
			// 没数据了
			return nil
		}
	}
}
