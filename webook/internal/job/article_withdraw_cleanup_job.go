package job

import (
	"context"
	"errors"
	"time"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/pkg/logger"
	"gorm.io/gorm"
)

const (
	articleWithdrawCleanupLockKey = "rlock:cron_job:article_withdraw_cleanup"
	articleWithdrawCleanupTimeout = 30 * time.Second
	articleWithdrawCleanupLockTTL = time.Minute
)

// ArticleWithdrawCleanupJob 定期清理「撤回(仅自己可见)」且超过保留期的文章。
// 采用分布式锁防多副本并发重复执行，并在同一事务中基于精确 ID 批量原子删除两表。
type ArticleWithdrawCleanupJob struct {
	db            *gorm.DB
	l             logger.LoggerV1
	retentionDays int
	batchSize     int
	lockClient    *rlock.Client
	lockKey       string
	lockTTL       time.Duration
	timeout       time.Duration
}

func NewArticleWithdrawCleanupJob(db *gorm.DB, l logger.LoggerV1, retentionDays, batchSize int) *ArticleWithdrawCleanupJob {
	if retentionDays <= 0 {
		retentionDays = 7
	}
	if batchSize <= 0 {
		batchSize = 200
	}
	return &ArticleWithdrawCleanupJob{
		db:            db,
		l:             l,
		retentionDays: retentionDays,
		batchSize:     batchSize,
		lockKey:       articleWithdrawCleanupLockKey,
		lockTTL:       articleWithdrawCleanupLockTTL,
		timeout:       articleWithdrawCleanupTimeout,
	}
}

// SetLockClient 注入可选分布式锁客户端（保持构造函数向后兼容）。
func (a *ArticleWithdrawCleanupJob) SetLockClient(client *rlock.Client) {
	a.lockClient = client
}

func (a *ArticleWithdrawCleanupJob) Name() string {
	return "ArticleWithdrawCleanup"
}

func (a *ArticleWithdrawCleanupJob) Run() error {
	if a.lockClient != nil {
		lockKey := a.lockKey
		if lockKey == "" {
			lockKey = articleWithdrawCleanupLockKey
		}
		lockTTL := a.lockTTL
		if lockTTL <= 0 {
			lockTTL = articleWithdrawCleanupLockTTL
		}
		lockCtx, lockCancel := context.WithTimeout(context.Background(), 2*time.Second)
		lock, err := a.lockClient.TryLock(lockCtx, lockKey, lockTTL)
		lockCancel()
		if err != nil {
			if errors.Is(err, rlock.ErrFailedToPreemptLock) {
				if a.l != nil {
					a.l.Info("撤回文章清理任务未抢到分布式锁，跳过本次执行", logger.String("key", lockKey))
				}
				return nil
			}
			if a.l != nil {
				a.l.Warn("撤回文章清理任务获取分布式锁失败", logger.String("key", lockKey), logger.Error(err))
			}
			return err
		}
		defer func() {
			unlockCtx, unlockCancel := context.WithTimeout(context.Background(), time.Second)
			defer unlockCancel()
			if uErr := lock.Unlock(unlockCtx); uErr != nil && !errors.Is(uErr, rlock.ErrLockNotHold) && a.l != nil {
				a.l.Warn("释放撤回文章清理分布式锁失败", logger.String("key", lockKey), logger.Error(uErr))
			}
		}()
	}

	timeout := a.timeout
	if timeout <= 0 {
		timeout = articleWithdrawCleanupTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cutoff := time.Now().Add(-time.Duration(a.retentionDays) * 24 * time.Hour).UnixMilli()
	privateStatus := domain.ArticleStatusPrivate.ToUint8()
	return a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []int64
		if err := tx.Raw(
			"SELECT id FROM articles WHERE status = ? AND utime < ? ORDER BY id ASC LIMIT ?",
			privateStatus, cutoff, a.batchSize,
		).Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}

		// 先删线上表，再删制作库，基于同一批精确 ID 保证双表原子一致。
		pubRes := tx.Exec("DELETE FROM published_articles WHERE id IN ?", ids)
		if pubRes.Error != nil {
			return pubRes.Error
		}

		artRes := tx.Exec("DELETE FROM articles WHERE id IN ?", ids)
		if artRes.Error != nil {
			return artRes.Error
		}

		if a.l != nil {
			a.l.Info("撤回文章清理完成",
				logger.Int64("cutoff_utime", cutoff),
				logger.Int64("retention_days", int64(a.retentionDays)),
				logger.Int64("batch_size", int64(a.batchSize)),
				logger.Int64("selected_ids", int64(len(ids))),
				logger.Int64("deleted_published_rows", pubRes.RowsAffected),
				logger.Int64("deleted_article_rows", artRes.RowsAffected))
		}
		return nil
	})
}

