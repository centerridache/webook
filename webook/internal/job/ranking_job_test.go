package job

import (
	"context"
	"errors"
	"testing"
	"time"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.opentelemetry.io/otel"
	"go.uber.org/mock/gomock"
)

type stubRankingService struct {
	err   error
	calls int
}

func (s *stubRankingService) TopN(ctx context.Context) error {
	s.calls++
	return s.err
}

type stubJob struct {
	name string
	err  error
}

func (s stubJob) Name() string { return s.name }
func (s stubJob) Run() error   { return s.err }

func TestRankingJob_CloseWithNilLockDoesNotPanic(t *testing.T) {
	j := NewRankingJob(&stubRankingService{}, nil, &logger.NopLogger{}, time.Second)
	assert.NotPanics(t, func() {
		err := j.Close()
		assert.NoError(t, err)
	})
}

func TestRankingJob_RunAndCloseNoDeadlock(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	// Lock acquisition succeeds via Eval (rlock uses lua script to lock/refresh/unlock)
	lockCmd := redis.NewCmd(context.Background())
	lockCmd.SetVal("OK")
	cmd.EXPECT().Eval(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(lockCmd).AnyTimes()

	// Unlock or SetNX fallback if rlock uses SetNX
	setNXCmd := redis.NewBoolCmd(context.Background())
	setNXCmd.SetVal(true)
	cmd.EXPECT().SetNX(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(setNXCmd).AnyTimes()

	svc := &stubRankingService{}
	client := rlock.NewClient(cmd)
	j := NewRankingJob(svc, client, &logger.NopLogger{}, 400*time.Millisecond)

	done := make(chan error, 1)
	go func() {
		if err := j.Run(); err != nil {
			done <- err
			return
		}
		// Wait briefly so AutoRefresh goroutine starts, then verify a second Run and Close do not deadlock
		time.Sleep(50 * time.Millisecond)
		if err := j.Run(); err != nil {
			done <- err
			return
		}
		_ = j.Close()
		done <- nil
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
		assert.Equal(t, 2, svc.calls)
	case <-time.After(3 * time.Second):
		t.Fatal("RankingJob Run/Close deadlocked while AutoRefresh was active")
	}
}

func TestCronJobBuilder_SuccessMetricLabel(t *testing.T) {
	p := prometheus.NewSummaryVec(prometheus.SummaryOpts{
		Namespace: "test_webook",
		Subsystem: "cron",
		Name:      "job_duration",
		Help:      "test cron job metric",
	}, []string{"name", "success"})

	builder := &CronJobBuilder{
		l:      &logger.NopLogger{},
		p:      p,
		tracer: otel.GetTracerProvider().Tracer("test"),
	}

	okJob := builder.Build(stubJob{name: "ok_job", err: nil})
	okJob.Run()

	failJob := builder.Build(stubJob{name: "fail_job", err: errors.New("boom")})
	failJob.Run()

	getCount := func(name, success string) uint64 {
		obs := p.WithLabelValues(name, success)
		m, ok := obs.(prometheus.Metric)
		require.True(t, ok)
		var pb dto.Metric
		require.NoError(t, m.Write(&pb))
		return pb.GetSummary().GetSampleCount()
	}

	assert.Equal(t, uint64(1), getCount("ok_job", "true"))
	assert.Equal(t, uint64(0), getCount("ok_job", "false"))
	assert.Equal(t, uint64(1), getCount("fail_job", "false"))
	assert.Equal(t, uint64(0), getCount("fail_job", "true"))
}
