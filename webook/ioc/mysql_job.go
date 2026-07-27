package ioc

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/job"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/pkg/logger"
)

func InitScheduler(l logger.LoggerV1,
	local *job.LocalFuncExecutor,
	svc service.JobService) *job.Scheduler {
	res := job.NewScheduler(svc, l)
	res.RegisterExecutor(local)
	return res
}

func InitLocalFuncExecutor(svc service.RankingService) *job.LocalFuncExecutor {
	res := job.NewLocalFuncExecutor()
	// 要在数据库里面插入一条记录
	// ranking job 的记录，通过管理任务接口来插入
	res.RegisterFuncs("ranking", func(ctx context.Context, j domain.Job) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return svc.TopN(ctx)
	})
	return res
}
