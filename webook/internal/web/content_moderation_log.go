package web

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/spf13/viper"
	"gorm.io/driver/mysql"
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

var reviewLogDB struct {
	once sync.Once
	db   *gorm.DB
}

func initReviewLogDB() *gorm.DB {
	reviewLogDB.once.Do(func() {
		type cfg struct {
			DSN string `yaml:"dsn"`
		}
		c := cfg{DSN: "root:root@tcp(localhost:13316)/webook"}
		_ = viper.UnmarshalKey("db", &c)
		if strings.TrimSpace(c.DSN) == "" {
			return
		}
		db, err := gorm.Open(mysql.Open(c.DSN), &gorm.Config{})
		if err != nil {
			return
		}
		_ = db.AutoMigrate(&contentReviewLog{})
		reviewLogDB.db = db
	})
	return reviewLogDB.db
}

func writeModerationLog(ctx context.Context, uid int64, title, content string, res articleModerationResult, err error, startedAt time.Time) {
	db := initReviewLogDB()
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
	_ = db.WithContext(ctx).Create(&contentReviewLog{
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

