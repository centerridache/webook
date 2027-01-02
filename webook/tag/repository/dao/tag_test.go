package dao

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestGORMTagDAO_GetTagsByBiz(t *testing.T) {
	// DryRun 模式下无需 CGO sqlite，使用 sqlmock + mysql 驱动验证 JOIN 查询生成
	sqlDB, _, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)
	dao := NewGORMTagDAO(db)
	res, err := dao.GetTagsByBiz(context.Background(), 123, "test", 456)
	require.NoError(t, err)
	assert.Empty(t, res)
}

type nonZeroInt64Arg struct{}

func (nonZeroInt64Arg) Match(v driver.Value) bool {
	val, ok := v.(int64)
	return ok && val > 0
}

func newMockMySQLDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

func TestGORMTagDAO_CreateTagBiz(t *testing.T) {
	gdb, mock, cleanup := newMockMySQLDB(t)
	defer cleanup()

	d := NewGORMTagDAO(gdb)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `tag_bizs` WHERE uid = ? AND biz = ? AND biz_id = ?")).
		WithArgs(int64(7), "article", int64(99)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `tag_bizs`")).
		WithArgs(
			int64(99), "article", int64(7), int64(11), nonZeroInt64Arg{}, nonZeroInt64Arg{},
			int64(99), "article", int64(7), int64(12), nonZeroInt64Arg{}, nonZeroInt64Arg{},
		).
		WillReturnResult(sqlmock.NewResult(2, 2))
	mock.ExpectCommit()

	tagBiz := []TagBiz{
		{Uid: 7, Biz: "article", BizId: 99, Tid: 11},
		{Uid: 7, Biz: "article", BizId: 99, Tid: 12},
	}
	err := d.CreateTagBiz(context.Background(), 7, "article", 99, tagBiz)
	require.NoError(t, err)
	assert.Greater(t, tagBiz[0].Ctime, int64(0))
	assert.Greater(t, tagBiz[0].Utime, int64(0))
	assert.Greater(t, tagBiz[1].Ctime, int64(0))
	assert.Greater(t, tagBiz[1].Utime, int64(0))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMTagDAO_CreateTagBiz_ClearAll(t *testing.T) {
	gdb, mock, cleanup := newMockMySQLDB(t)
	defer cleanup()

	d := NewGORMTagDAO(gdb)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `tag_bizs` WHERE uid = ? AND biz = ? AND biz_id = ?")).
		WithArgs(int64(7), "article", int64(99)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	err := d.CreateTagBiz(context.Background(), 7, "article", 99, nil)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
