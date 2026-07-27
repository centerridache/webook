package job

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/pkg/logger"
	"gorm.io/gorm"
)

// ArticleWithdrawCleanupJob 定期清理「撤回(仅自己可见)」且超过保留期的文章。
// 采用批量删除，避免单次扫描/删除过大。
type ArticleWithdrawCleanupJob struct {
	db            *gorm.DB
	l             logger.LoggerV1
	retentionDays int
	batchSize     int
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
	}
}

func (a *ArticleWithdrawCleanupJob) Name() string {
	return "ArticleWithdrawCleanup"
}

func (a *ArticleWithdrawCleanupJob) Run() error {
	cutoff := time.Now().Add(-time.Duration(a.retentionDays) * 24 * time.Hour).UnixMilli()
	privateStatus := domain.ArticleStatusPrivate.ToUint8()
	return a.db.WithContext(context.Background()).Transaction(func(tx *gorm.DB) error {
		// 先删线上表，再删制作库，减少对读者侧查询的影响。
		pubRes := tx.Exec(
			"DELETE FROM published_articles WHERE status = ? AND utime < ? LIMIT ?",
			privateStatus, cutoff, a.batchSize,
		)
		if pubRes.Error != nil {
			return pubRes.Error
		}

		artRes := tx.Exec(
			"DELETE FROM articles WHERE status = ? AND utime < ? LIMIT ?",
			privateStatus, cutoff, a.batchSize,
		)
		if artRes.Error != nil {
			return artRes.Error
		}

		a.l.Info("撤回文章清理完成",
			logger.Int64("cutoff_utime", cutoff),
			logger.Int64("retention_days", int64(a.retentionDays)),
			logger.Int64("batch_size", int64(a.batchSize)),
			logger.Int64("deleted_published_rows", pubRes.RowsAffected),
			logger.Int64("deleted_article_rows", artRes.RowsAffected))
		return nil
	})
}

