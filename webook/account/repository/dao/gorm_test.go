package dao

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newMockAccountDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

func TestAccountGORMDAO_AddActivities_InsertsActivityFirstAndUsesAmountWithOnConflict(t *testing.T) {
	db, mock, cleanup := newMockAccountDB(t)
	defer cleanup()

	act := AccountActivity{
		Uid:         2002,
		Biz:         "reward",
		BizId:       42,
		Account:     99999, // intentionally distinct from Amount
		AccountType: 1,
		Amount:      500,
		Currency:    "CNY",
		Ctime:       1000,
		Utime:       1000,
	}

	mock.ExpectBegin()
	// 1. Insert account_activities FIRST
	mock.ExpectExec("INSERT INTO `account_activities`").
		WithArgs(act.Uid, act.Biz, act.BizId, act.Account, act.AccountType, act.Amount, act.Currency, act.Ctime, act.Utime).
		WillReturnResult(sqlmock.NewResult(1, 1))
	// 2. Upsert accounts with ON DUPLICATE KEY UPDATE and Balance == act.Amount (500), NOT act.Account (99999)
	mock.ExpectExec("INSERT INTO `accounts` .* ON DUPLICATE KEY UPDATE `balance`=`balance` \\+ \\?,`utime`=\\?").
		WithArgs(
			act.Uid,
			act.Account,
			act.AccountType,
			act.Amount, // Balance must be act.Amount (500), NOT act.Account (99999)
			act.Currency,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			act.Amount, // ON DUPLICATE KEY UPDATE balance + act.Amount
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	d := NewCreditGORMDAO(db)
	err := d.AddActivities(context.Background(), act)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountGORMDAO_AddActivities_IdempotentOnDuplicate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dupErr error
	}{
		{
			name:   "MySQL 1062 duplicate entry",
			dupErr: &mysqlDriver.MySQLError{Number: 1062, Message: "Duplicate entry 'reward-42' for key 'idx_biz_acct'"},
		},
		{
			name:   "SQLite unique constraint failed",
			dupErr: errors.New("UNIQUE constraint failed: account_activities.biz, account_activities.biz_id"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, cleanup := newMockAccountDB(t)
			defer cleanup()

			mock.ExpectBegin()
			mock.ExpectExec("INSERT INTO `account_activities`").
				WillReturnError(tc.dupErr)
			// Expect NO accounts UPDATE/INSERT — transaction commits cleanly with nil error!
			mock.ExpectCommit()

			d := NewCreditGORMDAO(db)
			err := d.AddActivities(context.Background(), AccountActivity{
				Uid:         2002,
				Biz:         "reward",
				BizId:       42,
				Account:     2002,
				AccountType: 1,
				Amount:      500,
				Currency:    "CNY",
			})
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
