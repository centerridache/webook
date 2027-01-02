package connpool

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoubleWritePool_PatternDstOnly_BeginTxUsesDst(t *testing.T) {
	srcDB, srcMock, err := sqlmock.New()
	require.NoError(t, err)
	defer srcDB.Close()

	dstDB, dstMock, err := sqlmock.New()
	require.NoError(t, err)
	defer dstDB.Close()

	dstMock.ExpectBegin()
	dstMock.ExpectExec("INSERT INTO items").WillReturnResult(sqlmock.NewResult(1, 1))
	dstMock.ExpectCommit()

	pool := NewDoubleWritePool(srcDB, dstDB, PatternDstOnly)
	txPool, err := pool.BeginTx(context.Background(), nil)
	require.NoError(t, err)

	tx := txPool.(*DoubleWritePoolTx)
	assert.Nil(t, tx.src)
	assert.NotNil(t, tx.dst)

	_, err = tx.ExecContext(context.Background(), "INSERT INTO items VALUES (1)")
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	require.NoError(t, srcMock.ExpectationsWereMet())
	require.NoError(t, dstMock.ExpectationsWereMet())
}

func TestDoubleWritePool_ExecContext_IgnoresSecondaryError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pattern string
	}{
		{name: "SRC_FIRST ignores dst error", pattern: PatternSrcFirst},
		{name: "DST_FIRST ignores src error", pattern: PatternDstFirst},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srcDB, srcMock, err := sqlmock.New()
			require.NoError(t, err)
			defer srcDB.Close()
			dstDB, dstMock, err := sqlmock.New()
			require.NoError(t, err)
			defer dstDB.Close()

			if tc.pattern == PatternSrcFirst {
				srcMock.ExpectExec("UPDATE t SET a = 1").WillReturnResult(sqlmock.NewResult(0, 1))
				dstMock.ExpectExec("UPDATE t SET a = 1").WillReturnError(errors.New("dst down"))
			} else {
				dstMock.ExpectExec("UPDATE t SET a = 1").WillReturnResult(sqlmock.NewResult(0, 1))
				srcMock.ExpectExec("UPDATE t SET a = 1").WillReturnError(errors.New("src down"))
			}

			pool := NewDoubleWritePool(srcDB, dstDB, tc.pattern)
			res, err := pool.ExecContext(context.Background(), "UPDATE t SET a = 1")
			require.NoError(t, err)
			require.NotNil(t, res)

			require.NoError(t, srcMock.ExpectationsWereMet())
			require.NoError(t, dstMock.ExpectationsWereMet())
		})
	}
}

func TestDoubleWritePoolTx_ExecContext_IgnoresSecondaryError(t *testing.T) {
	srcDB, srcMock, err := sqlmock.New()
	require.NoError(t, err)
	defer srcDB.Close()
	dstDB, dstMock, err := sqlmock.New()
	require.NoError(t, err)
	defer dstDB.Close()

	srcMock.ExpectBegin()
	dstMock.ExpectBegin()
	srcMock.ExpectExec("UPDATE t SET a = 2").WillReturnResult(sqlmock.NewResult(0, 1))
	dstMock.ExpectExec("UPDATE t SET a = 2").WillReturnError(errors.New("dst tx failed"))
	srcMock.ExpectCommit()
	dstMock.ExpectCommit()

	pool := NewDoubleWritePool(srcDB, dstDB, PatternSrcFirst)
	txPool, err := pool.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	tx := txPool.(*DoubleWritePoolTx)

	res, err := tx.ExecContext(context.Background(), "UPDATE t SET a = 2")
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NoError(t, tx.Commit())

	require.NoError(t, srcMock.ExpectationsWereMet())
	require.NoError(t, dstMock.ExpectationsWereMet())
}

func TestDoubleWritePoolTx_CommitAndRollback_CleanupSecondaryOnPrimaryFailure(t *testing.T) {
	t.Run("Commit rolls back secondary when primary commit fails", func(t *testing.T) {
		srcDB, srcMock, err := sqlmock.New()
		require.NoError(t, err)
		defer srcDB.Close()
		dstDB, dstMock, err := sqlmock.New()
		require.NoError(t, err)
		defer dstDB.Close()

		srcMock.ExpectBegin()
		dstMock.ExpectBegin()
		srcMock.ExpectCommit().WillReturnError(errors.New("src commit failed"))
		dstMock.ExpectRollback()

		pool := NewDoubleWritePool(srcDB, dstDB, PatternSrcFirst)
		txPool, err := pool.BeginTx(context.Background(), nil)
		require.NoError(t, err)

		err = txPool.(*DoubleWritePoolTx).Commit()
		require.Error(t, err)
		require.NoError(t, srcMock.ExpectationsWereMet())
		require.NoError(t, dstMock.ExpectationsWereMet())
	})

	t.Run("Rollback still rolls back secondary when primary rollback fails", func(t *testing.T) {
		srcDB, srcMock, err := sqlmock.New()
		require.NoError(t, err)
		defer srcDB.Close()
		dstDB, dstMock, err := sqlmock.New()
		require.NoError(t, err)
		defer dstDB.Close()

		srcMock.ExpectBegin()
		dstMock.ExpectBegin()
		srcMock.ExpectRollback().WillReturnError(errors.New("src rollback failed"))
		dstMock.ExpectRollback()

		pool := NewDoubleWritePool(srcDB, dstDB, PatternSrcFirst)
		txPool, err := pool.BeginTx(context.Background(), nil)
		require.NoError(t, err)

		err = txPool.(*DoubleWritePoolTx).Rollback()
		require.Error(t, err)
		require.NoError(t, srcMock.ExpectationsWereMet())
		require.NoError(t, dstMock.ExpectationsWereMet())
	})
}
