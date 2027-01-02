package dao

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/reward/domain"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestRewardGORMDAO_UpdateStatus(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB.Close()

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `rewards` SET `status`=\\?,`utime`=\\? WHERE id = \\? AND status = \\?").
		WithArgs(uint8(domain.RewardStatusPayed), sqlmock.AnyArg(), int64(42), uint8(domain.RewardStatusInit)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	d := NewRewardGORMDAO(db)
	err = d.UpdateStatus(context.Background(), 42, uint8(domain.RewardStatusPayed))
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
