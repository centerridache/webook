package dao

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newInteractiveMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gdb, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)
	return gdb, mock, func() { _ = sqlDB.Close() }
}

func TestGORMInteractiveDAO_InsertLikeInfo_Idempotent(t *testing.T) {
	gdb, mock, cleanup := newInteractiveMockDB(t)
	defer cleanup()
	d := NewGORMInteractiveDAO(gdb)

	// 1. First-time like: status=0 update hits 0 rows, insert hits 1 row => updates interactives & returns changed=true
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user_like_bizs` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `user_like_bizs`")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `interactives`")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	changed, err := d.InsertLikeInfo(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.True(t, changed)

	// 2. Repeat like when already liked: status=0 update hits 0 rows, insert on conflict do nothing hits 0 rows => NO interactives update, changed=false
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user_like_bizs` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `user_like_bizs`")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	changed, err = d.InsertLikeInfo(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.False(t, changed)

	// 3. Re-like after unlike (status=0 -> 1 hits 1 row) => increments interactives & returns changed=true
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user_like_bizs` SET")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `interactives`")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	changed, err = d.InsertLikeInfo(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.True(t, changed)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMInteractiveDAO_DeleteLikeInfo_ZeroRowNoDecrement(t *testing.T) {
	gdb, mock, cleanup := newInteractiveMockDB(t)
	defer cleanup()
	d := NewGORMInteractiveDAO(gdb)

	// Zero-row unlike must NOT decrement interactives
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user_like_bizs` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	changed, err := d.DeleteLikeInfo(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.False(t, changed)

	// Active unlike (1 row affected) decrements interactives and returns changed=true
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user_like_bizs` SET")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `interactives` SET")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	changed, err = d.DeleteLikeInfo(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.True(t, changed)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMInteractiveDAO_DeleteCollectionBiz_ZeroRowNoDecrement(t *testing.T) {
	gdb, mock, cleanup := newInteractiveMockDB(t)
	defer cleanup()
	d := NewGORMInteractiveDAO(gdb)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `user_collection_bizs`")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	changed, err := d.DeleteCollectionBiz(context.Background(), "article", 10, 100)
	require.NoError(t, err)
	assert.False(t, changed)

	require.NoError(t, mock.ExpectationsWereMet())
}
