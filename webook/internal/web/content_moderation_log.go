package web

import (
	"context"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

type contentReviewLog struct {
	ID         int64  `gorm:"primaryKey,autoIncrement"`
	UID        int64  `gorm:"index"`
	Title      string `gorm:"type:varchar(512)"`
	Allow      bool
	Provider   string `gorm:"type:varchar(32)"`
	Reason     string `gorm:"type:varchar(2048)"`
	ErrorMsg   string `gorm:"type:varchar(1024)"`
	LatencyMS  int64
	ContentLen int
	Ctime      int64
}

var reviewLogStore struct {
	mu       sync.RWMutex
	db       *gorm.DB
	migrated bool
}

// SetModerationLogDB 由 IoC 容器统一注入共享的 *gorm.DB（复用连接池、OTel 追踪与 Prometheus 指标），
// 消除在 Web 层绕过依赖注入私自建立数据库连接的历史问题；单元测试未注入时自动跳过落库。
func SetModerationLogDB(db *gorm.DB) {
	reviewLogStore.mu.Lock()
	defer reviewLogStore.mu.Unlock()
	reviewLogStore.db = db
	reviewLogStore.migrated = false
}

func getReviewLogDB() *gorm.DB {
	reviewLogStore.mu.RLock()
	db := reviewLogStore.db
	migrated := reviewLogStore.migrated
	reviewLogStore.mu.RUnlock()
	if db == nil {
		return nil
	}
	if !migrated {
		reviewLogStore.mu.Lock()
		if reviewLogStore.db != nil && !reviewLogStore.migrated {
			_ = reviewLogStore.db.AutoMigrate(&contentReviewLog{})
			reviewLogStore.migrated = true
		}
		db = reviewLogStore.db
		reviewLogStore.mu.Unlock()
	}
	return db
}

func writeModerationLog(ctx context.Context, uid int64, title, content string, res articleModerationResult, err error, startedAt time.Time) {
	db := getReviewLogDB()
	if db == nil {
		return
	}
	reason := strings.TrimSpace(res.Reason)
	if reason == "" && err == nil {
		reason = "审核通过"
	}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	} else if res.Err != nil {
		errMsg = res.Err.Error()
	}
	now := time.Now().UnixMilli()
	latency := time.Since(startedAt).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	logCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = db.WithContext(logCtx).Create(&contentReviewLog{
		UID:        uid,
		Title:      title,
		Allow:      res.Allow,
		Provider:   res.Provider,
		Reason:     reason,
		ErrorMsg:   errMsg,
		LatencyMS:  latency,
		ContentLen: len([]rune(content)),
		Ctime:      now,
	}).Error
}
