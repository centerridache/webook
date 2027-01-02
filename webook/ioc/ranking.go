package ioc

import (
	"strings"
	"time"

	"github.com/webook-project/webook/webook/internal/job"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/pkg/logger"
	rlock "github.com/gotomicro/redis-lock"
	"github.com/robfig/cron/v3"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

//func InitRankingJob(svc service.RankingService,
//	l logger.LoggerV1,
//	rlockClient *rlock.Client) (*job.RankingJob, func()) {
//	j := job.NewRankingJob(svc, time.Second*30, rlockClient, l)
//	return j, func() {
//		j.Close()
//	}
//}

func InitRankingJob(svc service.RankingService,
	rlockClient *rlock.Client,
	l logger.LoggerV1) *job.RankingJob {
	return job.NewRankingJob(svc, rlockClient, l, time.Second*30)
}

func InitArticleWithdrawCleanupJob(db *gorm.DB, rlockClient *rlock.Client, l logger.LoggerV1) *job.ArticleWithdrawCleanupJob {
	retentionDays := viper.GetInt("jobs.article_withdraw_cleanup.retention_days")
	if retentionDays <= 0 {
		retentionDays = 7
	}
	batchSize := viper.GetInt("jobs.article_withdraw_cleanup.batch_size")
	if batchSize <= 0 {
		batchSize = 200
	}
	j := job.NewArticleWithdrawCleanupJob(db, l, retentionDays, batchSize)
	j.SetLockClient(rlockClient)
	return j
}

func InitAINewsDigestJob(db *gorm.DB, rlockClient *rlock.Client, l logger.LoggerV1) *job.AINewsDigestJob {
	j := job.NewAINewsDigestJob(db, l)
	j.SetLockClient(rlockClient)
	return j
}

func InitJobs(l logger.LoggerV1, rankingJob *job.RankingJob, cleanupJob *job.ArticleWithdrawCleanupJob, aiNewsJob *job.AINewsDigestJob) *cron.Cron {
	res := cron.New(cron.WithSeconds())
	cdb := job.NewCronJobBuilder(l)
	// 每三分钟执行一次
	_, err := res.AddJob("0 */3 * * * ?", cdb.Build(rankingJob))
	if err != nil {
		panic(err)
	}
	// 每天凌晨 03:30 清理一批撤回满 7 天的文章
	_, err = res.AddJob("0 30 3 * * ?", cdb.Build(cleanupJob))
	if err != nil {
		panic(err)
	}
	if aiNewsJob != nil && viper.GetBool("jobs.ai_news_digest.enable") {
		expr := strings.TrimSpace(viper.GetString("jobs.ai_news_digest.cron"))
		if expr == "" {
			expr = "0 0 8 * * ?"
		}
		_, err = res.AddJob(expr, cdb.Build(aiNewsJob))
		if err != nil {
			panic(err)
		}
	}
	return res
}
