package dao

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormMysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestFORMUerDAO_Insert(t *testing.T) {
	testCases := []struct {
		name string

		mock func(t *testing.T) *sql.DB
		ctx  context.Context
		user User

		wantErr error
	}{
		{
			name: "成功",
			mock: func(t *testing.T) *sql.DB {
				mockDB, mock, err := sqlmock.New()
				res := sqlmock.NewResult(3, 1)
				// 匹配任意字段,是正则表达式
				mock.ExpectExec("INSERT INTO `users`.*").
					WillReturnResult(res)
				require.NoError(t, err)
				return mockDB
			},
		},
		{
			name: "邮箱冲突",
			mock: func(t *testing.T) *sql.DB {
				mockDB, mock, err := sqlmock.New()
				// 匹配任意字段,是正则表达式
				mock.ExpectExec("INSERT INTO `users`.*").
					WillReturnError(&mysql.MySQLError{
						Number: 1062,
					})
				require.NoError(t, err)
				return mockDB
			},
			wantErr: ErrUserDuplicateEmail,
		},
		{
			name: "数据库错误",
			mock: func(t *testing.T) *sql.DB {
				mockDB, mock, err := sqlmock.New()
				// 匹配任意字段,是正则表达式
				mock.ExpectExec("INSERT INTO `users`.*").
					WillReturnError(errors.New("数据库错误"))
				require.NoError(t, err)
				return mockDB
			},
			wantErr: errors.New("数据库错误"),
		},
	}
	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			db, err := gorm.Open(gormMysql.New(gormMysql.Config{
				Conn: tt.mock(t),
				// 跳过初始化，因为我们没有实际的数据库连接
				SkipInitializeWithVersion: true,
			}), &gorm.Config{
				// 禁用自动 Ping
				DisableAutomaticPing: true,
				// 跳过默认事务，因为我们没有实际的数据库连接
				SkipDefaultTransaction: true,
			})
			d := NewGORMUserDAO(db)
			err = d.Insert(tt.ctx, tt.user)
			assert.Equal(t, tt.wantErr, err)
		})
	}
}
