package service

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/pkg/logger"
)

type JobService interface {
	// Preempt 抢占
	Preempt(ctx context.Context) (domain.Job, error)
	ResetNextTime(ctx context.Context, j domain.Job) error
}

type cronJobService struct {
	repo            repository.JobRepository
	refreshInterval time.Duration
	l               logger.LoggerV1
}

func (p *cronJobService) Preempt(ctx context.Context) (domain.Job, error) {
	j, err := p.repo.Preempt(ctx)
	if err != nil {
		return domain.Job{}, err
	}

	// 续约
	ticker := time.NewTicker(p.refreshInterval)
	go func() {
		for {
			select {
			case <-ticker.C:
				p.refresh(j.Id)
			}
		}
	}()

	j.CancelFunc = func() error {
		ticker.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		return p.repo.Release(ctx, j.Id)
	}
	return j, nil
}

func (p *cronJobService) ResetNextTime(ctx context.Context, j domain.Job) error {
	next := j.NextTime()
	if next.IsZero() {
		// 没有下一次
		return p.repo.Stop(ctx, j.Id)
	}
	return p.repo.UpdateNextTime(ctx, j.Id, next)
}

func (p *cronJobService) refresh(id int64) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// 更新下更新时间就行
	// 续约失败逻辑是：处于running状态，但是更新时间在3分钟以前就表示没续约
	err := p.repo.UpdateUtime(ctx, id)
	if err != nil {
		p.l.Error("续约失败",
			logger.Error(err),
			logger.Int64("job_id", id))
	}
}
