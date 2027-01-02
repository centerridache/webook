package dao

import (
	"context"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestGORMCommentDAO_FindByBiz_OrdersDESC(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	gdb, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	d := NewCommentDAO(gdb)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT * FROM `comments` WHERE biz = ? AND biz_id = ? AND id < ? AND p_id IS NULL ORDER BY id DESC LIMIT ?")).
		WithArgs("article", int64(10), int64(100), 20).
		WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "biz", "biz_id", "content"}).
			AddRow(int64(99), int64(1), "article", int64(10), "newer").
			AddRow(int64(50), int64(2), "article", int64(10), "older"))

	res, err := d.FindByBiz(context.Background(), "article", 10, 100, 20)
	require.NoError(t, err)
	require.Len(t, res, 2)
	assert.Equal(t, int64(99), res[0].ID)
	assert.Equal(t, int64(50), res[1].ID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestComment_CompositeIndexTag(t *testing.T) {
	typ := reflect.TypeOf(Comment{})
	bizField, ok := typ.FieldByName("Biz")
	require.True(t, ok)
	bizIDField, ok := typ.FieldByName("BizID")
	require.True(t, ok)
	assert.Equal(t, "index:biz_type_id", bizField.Tag.Get("gorm"))
	assert.Equal(t, "index:biz_type_id", bizIDField.Tag.Get("gorm"))
}
