package job

import (
	"context"
	"strconv"
	"time"

	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/robfig/cron/v3"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

type CronJobBuilder struct {
	l      logger.LoggerV1
	p      *prometheus.SummaryVec
	tracer trace.Tracer
}

func NewCronJobBuilder(l logger.LoggerV1) *CronJobBuilder {
	p := prometheus.NewSummaryVec(prometheus.SummaryOpts{
		Namespace: "mygo",
		Subsystem: "cron",
		Help:      "定时任务执行情况",
		Name:      "corn_job",
	}, []string{"name", "success"})
	prometheus.MustRegister(p)
	return &CronJobBuilder{
		l:      l,
		p:      p,
		tracer: otel.GetTracerProvider().Tracer("webook/internal/job"),
	}
}

func (c *CronJobBuilder) Build(j Job) cron.Job {
	name := j.Name()
	return cronJobFuncAdapter(func() error {
		_, span := c.tracer.Start(context.Background(), name)
		defer span.End()
		start := time.Now()
		c.l.Debug("运行任务开始",
			logger.String("job_name", name),
		)
		var success bool
		defer func() {
			c.l.Debug("运行任务结束",
				logger.String("job_name", name),
			)
			duration := time.Since(start).Milliseconds()
			c.p.WithLabelValues(name,
				strconv.FormatBool(success)).Observe(float64(duration))
		}()
		err := j.Run()
		success = err == nil
		if err != nil {
			span.RecordError(err)
			c.l.Error("运行任务失败了",
				logger.Error(err),
				logger.String("job_name", name),
			)
		}
		return nil
	})
}

type cronJobFuncAdapter func() error

func (c cronJobFuncAdapter) Run() {
	_ = c()
}
