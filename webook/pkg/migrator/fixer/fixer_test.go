package fixer

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/migrator"
	"github.com/webook-project/webook/webook/pkg/migrator/events"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type fixEntity struct {
	Id  int64 `gorm:"primaryKey"`
	Val string
}

func (e fixEntity) TableName() string { return "fix_entities" }
func (e fixEntity) ID() int64         { return e.Id }
func (e fixEntity) CompareTo(t migrator.Entity) bool {
	other, ok := t.(fixEntity)
	return ok && e == other
}

func newMockFixDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

func TestOverrideFixer_NewAndFixDeleteAndUpsert(t *testing.T) {
	baseDB, baseMock, baseClose := newMockFixDB(t)
	defer baseClose()
	targetDB, targetMock, targetClose := newMockFixDB(t)
	defer targetClose()

	// NewOverrideFixer inspects columns and closes rows
	baseMock.ExpectQuery("SELECT \\* FROM `fix_entities` LIMIT \\?").
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val"}))

	f, err := NewOverrideFixer[fixEntity](baseDB, targetDB)
	require.NoError(t, err)
	assert.Equal(t, []string{"id", "val"}, f.columns)

	// Case 1: base has row -> upsert into target
	baseMock.ExpectQuery("SELECT \\* FROM `fix_entities` WHERE id = \\?").
		WithArgs(int64(10), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val"}).AddRow(10, "base-val"))
	targetMock.ExpectBegin()
	targetMock.ExpectExec("INSERT INTO `fix_entities` .* ON DUPLICATE KEY UPDATE").
		WithArgs("base-val", int64(10)).
		WillReturnResult(sqlmock.NewResult(10, 1))
	targetMock.ExpectCommit()

	require.NoError(t, f.Fix(context.Background(), 10))

	// Case 2: base missing row -> valid DELETE FROM `fix_entities` WHERE id = ?
	baseMock.ExpectQuery("SELECT \\* FROM `fix_entities` WHERE id = \\?").
		WithArgs(int64(11), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val"}))
	targetMock.ExpectBegin()
	targetMock.ExpectExec("DELETE FROM `fix_entities` WHERE id = \\?").
		WithArgs(int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	targetMock.ExpectCommit()

	require.NoError(t, f.Fix(context.Background(), 11))
	require.NoError(t, baseMock.ExpectationsWereMet())
	require.NoError(t, targetMock.ExpectationsWereMet())
}

func TestFixer_FixV2_UnequalReadsFromBaseAndUpdatesTarget(t *testing.T) {
	baseDB, baseMock, baseClose := newMockFixDB(t)
	defer baseClose()
	targetDB, targetMock, targetClose := newMockFixDB(t)
	defer targetClose()

	// Must query BASE (not target!) for unequal event
	baseMock.ExpectQuery("SELECT \\* FROM `fix_entities` WHERE id = \\?").
		WithArgs(int64(20), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "val"}).AddRow(20, "authoritative"))
	targetMock.ExpectBegin()
	targetMock.ExpectExec("UPDATE `fix_entities` SET `val`=\\? WHERE `id` = \\?").
		WithArgs("authoritative", int64(20)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	targetMock.ExpectCommit()

	f := &Fixer[fixEntity]{base: baseDB, target: targetDB, columns: []string{"id", "val"}}
	err := f.FixV2(context.Background(), events.InconsistentEvent{
		ID:   20,
		Type: events.InconsistentEventTypeUnequal,
	})
	require.NoError(t, err)
	require.NoError(t, baseMock.ExpectationsWereMet())
	require.NoError(t, targetMock.ExpectationsWereMet())
}
