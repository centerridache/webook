package ioc

import (
	"strings"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/redis/go-redis/v9"
	"github.com/robfig/cron/v3"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/payment/job"
	"github.com/webook-project/webook/webook/payment/service/wechat"
	"github.com/webook-project/webook/webook/pkg/logger"
)

func InitSyncWechatOrderJob(svc *wechat.NativePaymentService, l logger.LoggerV1) *job.SyncWechatOrderJob {
	var opts []job.SyncWechatOrderJobOption
	if addr := strings.TrimSpace(viper.GetString("redis.addr")); addr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: addr})
		opts = append(opts, job.WithLockClient(rlock.NewClient(rdb)))
	}
	return job.NewSyncWechatOrderJob(svc, l, opts...)
}

func InitJobs(l logger.LoggerV1, syncJob *job.SyncWechatOrderJob) *cron.Cron {
	c := cron.New(cron.WithSeconds())
	if syncJob != nil {
		_, err := c.AddFunc("0 */1 * * * ?", func() {
			if runErr := syncJob.Run(); runErr != nil && l != nil {
				l.Error("同步微信支付过期订单失败", logger.Error(runErr))
			}
		})
		if err != nil {
			panic(err)
		}
	}
	return c
}
