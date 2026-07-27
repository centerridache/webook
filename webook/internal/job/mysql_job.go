package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/pkg/logger"
	"golang.org/x/sync/semaphore"
)

type Executor interface {
	Name() string
	// Exec 是整个任务调度的上下文
	// 当从ctx.done 有信号的时候，就考虑结束执行
	Exec(ctx context.Context, j domain.Job) error
}

type HttpExecutor struct {
}

func (h *HttpExecutor) Name() string {
	return "http"
}

func (h *HttpExecutor) Exec(ctx context.Context, j domain.Job) error {
	type Config struct {
		Endpoint string
		Method   string
	}
	var config Config
	err := json.Unmarshal([]byte(j.Cfg), &config)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(config.Method, config.Endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusOK {
		return errors.New("执行失败")
	}
	defer resp.Body.Close()
	return nil
}

type LocalFuncExecutor struct {
	funcs map[string]func(ctx context.Context, j domain.Job) error
}

func NewLocalFuncExecutor() *LocalFuncExecutor {
	return &LocalFuncExecutor{funcs: make(map[string]func(ctx context.Context, j domain.Job) error)}
}

func (l *LocalFuncExecutor) Name() string {
	return "local"
}

func (l *LocalFuncExecutor) Exec(ctx context.Context, j domain.Job) error {
	fn, ok := l.funcs[j.Name]
	if !ok {
		return fmt.Errorf("未知任务 %s，是否注册？", j.Name)
	}
	return fn(ctx, j)
}

// Scheduler 调度器
type Scheduler struct {
	execs   map[string]Executor
	svc     service.JobService
	l       logger.LoggerV1
	limiter *semaphore.Weighted
}

func NewScheduler(svc service.JobService, l logger.LoggerV1) *Scheduler {
	return &Scheduler{
		svc:     svc,
		l:       l,
		execs:   make(map[string]Executor),
		limiter: semaphore.NewWeighted(200),
	}
}

func (l *LocalFuncExecutor) RegisterFuncs(name string, fn func(ctx context.Context, j domain.Job) error) {
	l.funcs[name] = fn
}

func (s *Scheduler) RegisterExecutor(exec Executor) {
	s.execs[exec.Name()] = exec
}

func (s *Scheduler) Schedule(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			// 退出调度循环
			return ctx.Err()
		}
		err := s.limiter.Acquire(ctx, 1)
		if err != nil {
			return err
		}
		// 一次调度的数据库查询时间
		dbCtx, cancel := context.WithTimeout(ctx, time.Second)
		j, err := s.svc.Preempt(dbCtx)
		cancel()
		if err != nil {
			s.l.Error("抢占任务失败", logger.Error(err))
		}

		exec, ok := s.execs[j.Executor]
		if !ok {
			// 线上继续，DEBUG就可以打断
			s.l.Error("获取任务执行器失败", logger.String("executor", j.Executor))
			continue
		}

		// 执行
		go func() {
			defer func() {
				s.limiter.Release(1)
				err1 := j.CancelFunc()
				if err1 != nil {
					s.l.Error("取消任务失败",
						logger.Error(err1),
						logger.Int64("job_id", j.Id),
					)
				}
			}()
			// 异步执行，不阻塞主调度循环
			// 执行完毕之后
			// 要考虑超时控制
			err1 := exec.Exec(ctx, j)
			if err1 != nil {
				// 在这里考虑重试
				s.l.Error("任务执行失败",
					logger.Error(err1),
					logger.Int64("job_id", j.Id),
				)
			}
			// 考虑下一次调度
			ctx, cancel := context.WithTimeout(ctx, time.Second)
			err1 = s.svc.ResetNextTime(ctx, j)
			cancel()
			if err1 != nil {
				s.l.Error("重置任务下次执行时间失败",
					logger.Error(err1),
					logger.Int64("job_id", j.Id),
				)
			}
		}()
	}
}
