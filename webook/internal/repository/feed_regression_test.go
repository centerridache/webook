package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestFeedRechecksCachedRanking(t *testing.T) {
	sqlDB, m, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	require.NoError(t, err)
	ctx := context.Background()
	local := cache.NewRankingLocalCache()
	require.NoError(t, local.Set(ctx, []domain.Article{{Id: 1, Title: "withdrawn", Status: domain.ArticleStatusPublished}, {Id: 2, Title: "old"}}))
	m.ExpectQuery("SELECT .*LEFT[(]content, 100[)].* FROM .published_articles. WHERE status = [?] AND id IN").
		WithArgs(domain.ArticleStatusPublished.ToUint8(), int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "content", "status"}).AddRow(2, "new", "summary", 2))
	got, err := NewCachedRankingRepository(nil, local, db).GetTopN(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "new", got[0].Title)
	require.Equal(t, "summary", got[0].Abstract())
	require.NoError(t, m.ExpectationsWereMet())
}
