package article

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormMysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newMockGORM(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gdb, err := gorm.Open(gormMysql.New(gormMysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)
	return gdb, mock
}

func TestGORMArticleDAO_ListPub_QueriesPublishedTableWithStatusFilter(t *testing.T) {
	gdb, mock := newMockGORM(t)
	dao := NewGORMArticleDAO(gdb)

	now := time.UnixMilli(1700000000000)
	rows := sqlmock.NewRows([]string{"id", "title", "content", "author_id", "status", "ctime", "utime"}).
		AddRow(11, "线上文章 A", "正文 A", 2, 2, 1699999000000, 1699999500000)

	// 验证必须查询 published_articles 线上表（而非 articles 草稿表）且携带 status = 2 过滤
	mock.ExpectQuery("SELECT \\* FROM `published_articles` WHERE utime <= \\? AND status = \\? ORDER BY utime DESC LIMIT \\?").
		WithArgs(now.UnixMilli(), articleStatusPublished, 20).
		WillReturnRows(rows)

	arts, err := dao.ListPub(context.Background(), now, 0, 20)
	require.NoError(t, err)
	require.Len(t, arts, 1)
	assert.Equal(t, int64(11), arts[0].Id)
	assert.Equal(t, uint8(2), arts[0].Status)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMArticleDAO_GetPubById_FiltersWithdrawnArticles(t *testing.T) {
	gdb, mock := newMockGORM(t)
	dao := NewGORMArticleDAO(gdb)

	rows := sqlmock.NewRows([]string{"id", "title", "content", "author_id", "status", "ctime", "utime"}).
		AddRow(88, "已发布文章", "内容", 3, 2, 1699999000000, 1699999500000)

	mock.ExpectQuery("SELECT \\* FROM `published_articles` WHERE id = \\? AND status = \\? ORDER BY `published_articles`\\.`id` LIMIT \\?").
		WithArgs(int64(88), articleStatusPublished, 1).
		WillReturnRows(rows)

	pub, err := dao.GetPubById(context.Background(), 88)
	require.NoError(t, err)
	assert.Equal(t, int64(88), pub.Id)
	assert.NoError(t, mock.ExpectationsWereMet())
}
