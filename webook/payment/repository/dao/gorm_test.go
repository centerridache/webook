package dao

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/payment/domain"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newMockPaymentDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

func TestPaymentGORMDAO_UpdateTxnIDAndStatus(t *testing.T) {
	t.Run("Init to Success with non-empty txn_id", func(t *testing.T) {
		db, mock, cleanup := newMockPaymentDB(t)
		defer cleanup()

		mock.ExpectBegin()
		mock.ExpectExec("UPDATE `payments` SET `status`=\\?,`txn_id`=\\?,`utime`=\\? WHERE biz_trade_no = \\? AND status = \\?").
			WithArgs(
				uint8(domain.PaymentStatusSuccess),
				sql.NullString{String: "wx-123", Valid: true},
				sqlmock.AnyArg(),
				"reward-10",
				uint8(domain.PaymentStatusInit),
			).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		d := NewPaymentGORMDAO(db)
		err := d.UpdateTxnIDAndStatus(context.Background(), "reward-10", "wx-123", domain.PaymentStatusSuccess)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Init to Failed writes NULL txn_id when empty", func(t *testing.T) {
		db, mock, cleanup := newMockPaymentDB(t)
		defer cleanup()

		mock.ExpectBegin()
		mock.ExpectExec("UPDATE `payments` SET `status`=\\?,`txn_id`=\\?,`utime`=\\? WHERE biz_trade_no = \\? AND status = \\?").
			WithArgs(
				uint8(domain.PaymentStatusFailed),
				sql.NullString{String: "", Valid: false},
				sqlmock.AnyArg(),
				"reward-11",
				uint8(domain.PaymentStatusInit),
			).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		d := NewPaymentGORMDAO(db)
		err := d.UpdateTxnIDAndStatus(context.Background(), "reward-11", "", domain.PaymentStatusFailed)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Success to Refund guards previous status == Success", func(t *testing.T) {
		db, mock, cleanup := newMockPaymentDB(t)
		defer cleanup()

		mock.ExpectBegin()
		mock.ExpectExec("UPDATE `payments` SET `status`=\\?,`txn_id`=\\?,`utime`=\\? WHERE biz_trade_no = \\? AND status = \\?").
			WithArgs(
				uint8(domain.PaymentStatusRefund),
				sql.NullString{String: "wx-123", Valid: true},
				sqlmock.AnyArg(),
				"reward-10",
				uint8(domain.PaymentStatusSuccess),
			).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		d := NewPaymentGORMDAO(db)
		err := d.UpdateTxnIDAndStatus(context.Background(), "reward-10", "wx-123", domain.PaymentStatusRefund)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestPaymentGORMDAO_FindExpiredPaymentByID(t *testing.T) {
	db, mock, cleanup := newMockPaymentDB(t)
	defer cleanup()

	cutoff := time.UnixMilli(1700000000000)
	rows := sqlmock.NewRows([]string{"id", "biz_trade_no", "status"}).
		AddRow(11, "reward-11", uint8(domain.PaymentStatusInit)).
		AddRow(12, "reward-12", uint8(domain.PaymentStatusInit))

	mock.ExpectQuery("SELECT \\* FROM `payments` WHERE status = \\? AND utime < \\? AND id > \\? ORDER BY id ASC LIMIT \\?").
		WithArgs(uint8(domain.PaymentStatusInit), cutoff.UnixMilli(), int64(10), 2).
		WillReturnRows(rows)

	d := NewPaymentGORMDAO(db)
	got, err := d.FindExpiredPaymentByID(context.Background(), 10, 2, cutoff)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, int64(11), got[0].Id)
	assert.Equal(t, int64(12), got[1].Id)
	require.NoError(t, mock.ExpectationsWereMet())
}
