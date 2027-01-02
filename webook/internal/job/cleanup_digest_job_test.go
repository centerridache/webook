package job

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	rlock "github.com/gotomicro/redis-lock"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newSQLMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)
	return db, mock
}

func TestArticleWithdrawCleanupJob_AtomicBatchDelete(t *testing.T) {
	db, mock := newSQLMockGormDB(t)
	privateStatus := domain.ArticleStatusPrivate.ToUint8()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM articles WHERE status = ? AND utime < ? ORDER BY id ASC LIMIT ?")).
		WithArgs(privateStatus, sqlmock.AnyArg(), 50).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(101).AddRow(202))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM published_articles WHERE id IN (?,?)")).
		WithArgs(int64(101), int64(202)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM articles WHERE id IN (?,?)")).
		WithArgs(int64(101), int64(202)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	j := NewArticleWithdrawCleanupJob(db, &logger.NopLogger{}, 7, 50)
	require.NoError(t, j.Run())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestArticleWithdrawCleanupJob_EmptyBatchSkipsDelete(t *testing.T) {
	db, mock := newSQLMockGormDB(t)
	privateStatus := domain.ArticleStatusPrivate.ToUint8()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM articles WHERE status = ? AND utime < ? ORDER BY id ASC LIMIT ?")).
		WithArgs(privateStatus, sqlmock.AnyArg(), 200).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectCommit()

	j := NewArticleWithdrawCleanupJob(db, &logger.NopLogger{}, 7, 200)
	require.NoError(t, j.Run())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestArticleWithdrawCleanupJob_RollbackOnSecondDeleteError(t *testing.T) {
	db, mock := newSQLMockGormDB(t)
	privateStatus := domain.ArticleStatusPrivate.ToUint8()
	wantErr := errors.New("deadlock on articles")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM articles WHERE status = ? AND utime < ? ORDER BY id ASC LIMIT ?")).
		WithArgs(privateStatus, sqlmock.AnyArg(), 10).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(55))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM published_articles WHERE id IN (?)")).
		WithArgs(int64(55)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM articles WHERE id IN (?)")).
		WithArgs(int64(55)).
		WillReturnError(wantErr)
	mock.ExpectRollback()

	j := NewArticleWithdrawCleanupJob(db, &logger.NopLogger{}, 7, 10)
	err := j.Run()
	assert.ErrorIs(t, err, wantErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestArticleWithdrawCleanupJob_DistributedLock(t *testing.T) {
	t.Run("skips execution when another replica holds lock", func(t *testing.T) {
		db, mock := newSQLMockGormDB(t)
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		cmd := redismocks.NewMockCmdable(ctrl)
		setNXCmd := redis.NewBoolCmd(context.Background())
		setNXCmd.SetVal(false)
		cmd.EXPECT().SetNX(gomock.Any(), articleWithdrawCleanupLockKey, gomock.Any(), gomock.Any()).
			Return(setNXCmd).Times(1)

		j := NewArticleWithdrawCleanupJob(db, &logger.NopLogger{}, 7, 10)
		j.SetLockClient(rlock.NewClient(cmd))

		require.NoError(t, j.Run())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("acquires lock, executes cleanup, and unlocks", func(t *testing.T) {
		db, mock := newSQLMockGormDB(t)
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		cmd := redismocks.NewMockCmdable(ctrl)
		setNXCmd := redis.NewBoolCmd(context.Background())
		setNXCmd.SetVal(true)
		cmd.EXPECT().SetNX(gomock.Any(), articleWithdrawCleanupLockKey, gomock.Any(), gomock.Any()).
			Return(setNXCmd).Times(1)

		unlockCmd := redis.NewCmd(context.Background())
		unlockCmd.SetVal(int64(1))
		cmd.EXPECT().Eval(gomock.Any(), gomock.Any(), []string{articleWithdrawCleanupLockKey}, gomock.Any()).
			Return(unlockCmd).Times(1)

		privateStatus := domain.ArticleStatusPrivate.ToUint8()
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM articles WHERE status = ? AND utime < ? ORDER BY id ASC LIMIT ?")).
			WithArgs(privateStatus, sqlmock.AnyArg(), 10).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM published_articles WHERE id IN (?)")).
			WithArgs(int64(7)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM articles WHERE id IN (?)")).
			WithArgs(int64(7)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		j := NewArticleWithdrawCleanupJob(db, &logger.NopLogger{}, 7, 10)
		j.SetLockClient(rlock.NewClient(cmd))

		require.NoError(t, j.Run())
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestAINewsDigestJob_DistributedLock(t *testing.T) {
	t.Run("disabled job skips redis lock and db", func(t *testing.T) {
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("jobs.ai_news_digest.enable", false)

		db, mock := newSQLMockGormDB(t)
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		cmd := redismocks.NewMockCmdable(ctrl) // zero expectations: must not hit Redis
		j := NewAINewsDigestJob(db, &logger.NopLogger{})
		j.SetLockClient(rlock.NewClient(cmd))

		require.NoError(t, j.Run())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("skips execution when lock is held by another replica", func(t *testing.T) {
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("jobs.ai_news_digest.enable", true)

		db, mock := newSQLMockGormDB(t)
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		cmd := redismocks.NewMockCmdable(ctrl)
		setNXCmd := redis.NewBoolCmd(context.Background())
		setNXCmd.SetVal(false)
		cmd.EXPECT().SetNX(gomock.Any(), aiNewsDigestLockKey, gomock.Any(), gomock.Any()).
			Return(setNXCmd).Times(1)

		j := NewAINewsDigestJob(db, &logger.NopLogger{})
		j.SetLockClient(rlock.NewClient(cmd))

		require.NoError(t, j.Run())
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
