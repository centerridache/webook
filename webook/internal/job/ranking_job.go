package job

import (
	"context"
	"sync"
	"time"

	"github.com/webook-project/webook/webook/pkg/logger"
	rlock "github.com/gotomicro/redis-lock"

	"github.com/webook-project/webook/webook/internal/service"
)

type RankingJob struct {
	svc       service.RankingService
	timeout   time.Duration
	client    *rlock.Client
	key       string
	l         logger.LoggerV1
	lock      *rlock.Lock
	localLock *sync.Mutex
}

func NewRankingJob(svc service.RankingService,
	client *rlock.Client,
	l logger.LoggerV1,
	timeout time.Duration) *RankingJob {
	// 根据你的数据量来，如果要是七天内的帖子数量很多，你就要设置长一点
	return &RankingJob{svc: svc,
		timeout:   timeout,
		client:    client,
		key:       "rlock:cron_job:ranking",
		l:         l,
		localLock: &sync.Mutex{},
	}
}

func (r *RankingJob) Name() string {
	return "Ranking"
}

func (r *RankingJob) Run() error {
	r.localLock.Lock()
	if r.lock == nil {
		// 说明当前节点没有拿到锁，尝试拿到，只给一秒
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		// 可以设置一个短的过期时间
		lock, err := r.client.Lock(ctx, r.key, r.timeout, &rlock.FixIntervalRetry{
			Interval: time.Millisecond * 100,
			Max:      3,
		}, time.Second)
		if err != nil {
			r.localLock.Unlock()
			// 没拿到应该是其他节点拿到锁
			return nil
		}
		r.lock = lock

		// 启动一个 goroutine 来自动续约，确保这里一直拿着锁
		// 注意：绝不能在持锁期间调用 AutoRefresh，否则会与后续 Run/Close 死锁
		go func(curLock *rlock.Lock) {
			err := curLock.AutoRefresh(r.timeout/2, time.Second)
			if err != nil && r.l != nil {
				// 退出续约，下一次继续抢
				r.l.Error("续约失败", logger.Error(err))
			}
			r.localLock.Lock()
			if r.lock == curLock {
				r.lock = nil
			}
			r.localLock.Unlock()
		}(lock)
	}
	r.localLock.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	return r.svc.TopN(ctx)
}

func (r *RankingJob) Close() error {
	r.localLock.Lock()
	lock := r.lock
	r.lock = nil
	r.localLock.Unlock()
	if lock == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return lock.Unlock(ctx)
}
