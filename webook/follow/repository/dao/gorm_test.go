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

func newFollowMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

func TestGORMFollowRelationDAO_CntFollowerAndFollowee(t *testing.T) {
	gdb, mock, cleanup := newFollowMockDB(t)
	defer cleanup()

	d := NewGORMFollowRelationDAO(gdb)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(follower) FROM `follow_relations` WHERE followee = ? AND (status = ? OR status = ?)")).
		WithArgs(int64(10), FollowRelationStatusUnknown, FollowRelationStatusActive).
		WillReturnRows(sqlmock.NewRows([]string{"count(follower)"}).AddRow(int64(3)))

	cnt, err := d.CntFollower(context.Background(), 10)
	require.NoError(t, err)
	assert.Equal(t, int64(3), cnt)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(followee) FROM `follow_relations` WHERE follower = ? AND (status = ? OR status = ?)")).
		WithArgs(int64(10), FollowRelationStatusUnknown, FollowRelationStatusActive).
		WillReturnRows(sqlmock.NewRows([]string{"count(followee)"}).AddRow(int64(5)))

	cnt, err = d.CntFollowee(context.Background(), 10)
	require.NoError(t, err)
	assert.Equal(t, int64(5), cnt)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMFollowRelationDAO_CreateFollowRelation_Idempotent(t *testing.T) {
	gdb, mock, cleanup := newFollowMockDB(t)
	defer cleanup()

	d := NewGORMFollowRelationDAO(gdb)

	// Case 1: first-time follow (update inactive=0, insert=1) => changed=true
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `follow_relations` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `follow_relations`")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	changed, err := d.CreateFollowRelation(context.Background(), FollowRelation{Follower: 1, Followee: 2})
	require.NoError(t, err)
	assert.True(t, changed)

	// Case 2: repeat follow when already active (update inactive=0, insert conflict=0) => changed=false
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `follow_relations` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `follow_relations`")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	changed, err = d.CreateFollowRelation(context.Background(), FollowRelation{Follower: 1, Followee: 2})
	require.NoError(t, err)
	assert.False(t, changed)

	// Case 3: re-follow previously inactive relation (update inactive=1) => changed=true
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `follow_relations` SET")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	changed, err = d.CreateFollowRelation(context.Background(), FollowRelation{Follower: 1, Followee: 2})
	require.NoError(t, err)
	assert.True(t, changed)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGORMFollowRelationDAO_UpdateStatus_Idempotent(t *testing.T) {
	gdb, mock, cleanup := newFollowMockDB(t)
	defer cleanup()

	d := NewGORMFollowRelationDAO(gdb)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `follow_relations` SET")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	changed, err := d.UpdateStatus(context.Background(), 2, 1, FollowRelationStatusInactive)
	require.NoError(t, err)
	assert.True(t, changed)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `follow_relations` SET")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	changed, err = d.UpdateStatus(context.Background(), 2, 1, FollowRelationStatusInactive)
	require.NoError(t, err)
	assert.False(t, changed)

	require.NoError(t, mock.ExpectationsWereMet())
}
