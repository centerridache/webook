package validator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/migrator"
	"github.com/webook-project/webook/webook/pkg/migrator/events"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type testEntity struct {
	Id    int64 `gorm:"primaryKey"`
	Val   string
	Utime int64
}

func (e testEntity) TableName() string { return "test_entities" }
func (e testEntity) ID() int64         { return e.Id }
func (e testEntity) CompareTo(t migrator.Entity) bool {
	other, ok := t.(testEntity)
	return ok && e == other
}

type recordProducer struct {
	mu   sync.Mutex
	evts []events.InconsistentEvent
}

func (p *recordProducer) ProduceInconsistentEvent(ctx context.Context, event events.InconsistentEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.evts = append(p.evts, event)
	return nil
}

func (p *recordProducer) list() []events.InconsistentEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]events.InconsistentEvent, len(p.evts))
	copy(out, p.evts)
	return out
}

func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)
	return db, mock, func() { _ = sqlDB.Close() }
}

func TestNewValidator_DefaultBatchSizeAndSetter(t *testing.T) {
	v := NewValidator[testEntity](nil, nil, "SRC", logger.NewNoOpLogger(), &recordProducer{})
	assert.Equal(t, 100, v.batchSize)
	v.BatchSize(50)
	assert.Equal(t, 50, v.batchSize)
	v.BatchSize(0)
	assert.Equal(t, 50, v.batchSize)
}

func TestValidator_BaseToTarget_DoesNotSkipOnTransientError(t *testing.T) {
	baseDB, baseMock, baseClose := newMockGormDB(t)
	defer baseClose()
	targetDB, targetMock, targetClose := newMockGormDB(t)
	defer targetClose()

	// Offset 0: transient DB error -> must retry Offset 0 (NOT skip to Offset 1!)
	baseMock.ExpectQuery("SELECT \\* FROM `test_entities` ORDER BY id,`test_entities`\\.`id` LIMIT \\?").
		WithArgs(1).
		WillReturnError(errors.New("transient db error"))
	// Retry Offset 0 succeeds
	baseMock.ExpectQuery("SELECT \\* FROM `test_entities` ORDER BY id,`test_entities`\\.`id` LIMIT \\?").
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}).AddRow(1, "v1", 10))
	// Target has mismatched value -> reports Unequal
	targetMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id = \\? ORDER BY `test_entities`\\.`id` LIMIT \\?").
		WithArgs(int64(1), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}).AddRow(1, "v2", 10))
	// Offset 1 returns empty -> ErrRecordNotFound -> loop exits (sleepInterval == 0)
	baseMock.ExpectQuery("SELECT \\* FROM `test_entities` ORDER BY id,`test_entities`\\.`id` LIMIT \\? OFFSET \\?").
		WithArgs(1, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}))

	prod := &recordProducer{}
	v := NewValidator[testEntity](baseDB, targetDB, "SRC", logger.NewNoOpLogger(), prod)
	v.retryInterval = time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	v.validateBaseToTarget(ctx)

	evts := prod.list()
	require.Len(t, evts, 1)
	assert.Equal(t, int64(1), evts[0].ID)
	assert.Equal(t, events.InconsistentEventTypeUnequal, evts[0].Type)
	require.NoError(t, baseMock.ExpectationsWereMet())
	require.NoError(t, targetMock.ExpectationsWereMet())
}

func TestValidator_TargetToBase_DetectsBaseMissingAndRespectsCancel(t *testing.T) {
	baseDB, baseMock, baseClose := newMockGormDB(t)
	defer baseClose()
	targetDB, targetMock, targetClose := newMockGormDB(t)
	defer targetClose()

	// Target returns IDs 1 and 2 with LIMIT 100 (default batchSize)
	targetMock.ExpectQuery("SELECT `id` FROM `test_entities` WHERE utime > \\? ORDER BY utime LIMIT \\?").
		WithArgs(int64(0), 100).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2))
	// Base only has ID 1 -> ID 2 is BaseMissing
	baseMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id IN \\(\\?,\\?\\)").
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}).AddRow(1, "v1", 10))

	prod := &recordProducer{}
	v := NewValidator[testEntity](baseDB, targetDB, "SRC", logger.NewNoOpLogger(), prod)
	v.SleepInterval(10 * time.Second) // long sleep; cancel must abort immediately

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		v.validateTargetToBase(ctx)
		close(done)
	}()

	require.Eventually(t, func() bool {
		return len(prod.list()) == 1
	}, time.Second, 10*time.Millisecond)

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("validateTargetToBase did not exit promptly on context cancel")
	}

	evts := prod.list()
	require.Len(t, evts, 1)
	assert.Equal(t, int64(2), evts[0].ID)
	assert.Equal(t, events.InconsistentEventTypeBaseMissing, evts[0].Type)
	require.NoError(t, baseMock.ExpectationsWereMet())
	require.NoError(t, targetMock.ExpectationsWereMet())
}

func TestCanalIncrValidator_ReturnsTargetQueryError(t *testing.T) {
	t.Run("base found, target errors -> returns err1 (not nil)", func(t *testing.T) {
		baseDB, baseMock, baseClose := newMockGormDB(t)
		defer baseClose()
		targetDB, targetMock, targetClose := newMockGormDB(t)
		defer targetClose()

		targetErr := errors.New("target db broken")
		baseMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id = \\?").
			WithArgs(int64(5), 1).
			WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}).AddRow(5, "a", 1))
		targetMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id = \\?").
			WithArgs(int64(5), 1).
			WillReturnError(targetErr)

		v := NewCanalIncrValidator[testEntity](baseDB, targetDB, "SRC", logger.NewNoOpLogger(), &recordProducer{})
		err := v.Validate(context.Background(), 5)
		require.ErrorIs(t, err, targetErr)
	})

	t.Run("base not found, target errors -> returns err1 (not ErrRecordNotFound)", func(t *testing.T) {
		baseDB, baseMock, baseClose := newMockGormDB(t)
		defer baseClose()
		targetDB, targetMock, targetClose := newMockGormDB(t)
		defer targetClose()

		targetErr := errors.New("target timeout")
		baseMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id = \\?").
			WithArgs(int64(6), 1).
			WillReturnRows(sqlmock.NewRows([]string{"id", "val", "utime"}))
		targetMock.ExpectQuery("SELECT \\* FROM `test_entities` WHERE id = \\?").
			WithArgs(int64(6), 1).
			WillReturnError(targetErr)

		v := NewCanalIncrValidator[testEntity](baseDB, targetDB, "SRC", logger.NewNoOpLogger(), &recordProducer{})
		err := v.Validate(context.Background(), 6)
		require.ErrorIs(t, err, targetErr)
	})
}
