package scheduler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/gormx/connpool"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/migrator"
	"github.com/webook-project/webook/webook/pkg/migrator/events"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type schedEntity struct {
	Id    int64 `gorm:"primaryKey"`
	Utime int64
}

func (s schedEntity) TableName() string { return "sched_entities" }
func (s schedEntity) ID() int64         { return s.Id }
func (s schedEntity) CompareTo(t migrator.Entity) bool {
	other, ok := t.(schedEntity)
	return ok && s == other
}

type noopProducer struct{}

func (noopProducer) ProduceInconsistentEvent(ctx context.Context, event events.InconsistentEvent) error {
	return nil
}

func TestBearerAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("fails closed when expected token is empty", func(t *testing.T) {
		r := gin.New()
		r.POST("/migrator/src_only", BearerAuthMiddleware(""), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPost, "/migrator/src_only", nil)
		req.Header.Set("Authorization", "Bearer anything")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("rejects missing or invalid bearer token", func(t *testing.T) {
		r := gin.New()
		r.POST("/migrator/src_only", BearerAuthMiddleware("secret-token-123"), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		for _, header := range []string{"", "Basic secret-token-123", "Bearer wrong"} {
			req := httptest.NewRequest(http.MethodPost, "/migrator/src_only", nil)
			if header != "" {
				req.Header.Set("Authorization", header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("allows valid bearer token", func(t *testing.T) {
		r := gin.New()
		r.POST("/migrator/src_only", BearerAuthMiddleware("secret-token-123"), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPost, "/migrator/src_only", nil)
		req.Header.Set("Authorization", "Bearer secret-token-123")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}

func TestScheduler_StartStopIncrementValidation_NoRace(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sqlDB1, _, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB1.Close()
	src, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB1, SkipInitializeWithVersion: true}), &gorm.Config{})
	require.NoError(t, err)

	sqlDB2, _, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB2.Close()
	dst, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB2, SkipInitializeWithVersion: true}), &gorm.Config{})
	require.NoError(t, err)

	pool := connpool.NewDoubleWritePool(sqlDB1, sqlDB2, connpool.PatternSrcOnly)
	s := NewScheduler[schedEntity](logger.NewNoOpLogger(), src, dst, pool, noopProducer{})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/migrator/incr/start", bytes.NewBufferString(`{}`))
			_, _ = s.StartIncrementValidation(c, StartIncrRequest{Utime: 0, Interval: 1000})
		}()
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			_, _ = s.StopIncrementValidation(c)
		}()
	}
	wg.Wait()

	// Final stop to clean up the last goroutine cleanly
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	_, err = s.StopIncrementValidation(c)
	require.NoError(t, err)
}
