package dao

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

var (
	ErrUserDuplicateEmail = errors.New("邮箱冲突")
	ErrUserNotFound       = gorm.ErrRecordNotFound
)

type UserDao interface {
	UpdateById(ctx context.Context, u User) error
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
	FindByPhone(ctx context.Context, phone string) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	Insert(ctx context.Context, u User) error
	FindById(ctx context.Context, id int64) (User, error)
	FindByWechat(ctx context.Context, openID string) (User, error)
}

type GormUserDAO struct {
	db *gorm.DB
}

func NewGORMUserDAO(db *gorm.DB) UserDao {
	return &GormUserDAO{
		db: db,
	}
}

func (dao *GormUserDAO) UpdateById(ctx context.Context, u User) error {
	now := time.Now()
	u.Utime = now.UnixMilli()
	// 下面会更新 Nickname、Birthday、AboutMe、Utime
	return dao.db.WithContext(ctx).Where("id=?", u.Id).Updates(u).Error
}

func (dao *GormUserDAO) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	now := time.Now().UnixMilli()
	return dao.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(map[string]any{
		"password": passwordHash,
		"utime":    now,
	}).Error
}

func (dao *GormUserDAO) FindByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := dao.db.WithContext(ctx).Where("email = ?", email).First(&u).Error
	return u, err
}

func (dao *GormUserDAO) FindByWechat(ctx context.Context, openID string) (User, error) {
	var u User
	err := dao.db.WithContext(ctx).Where("wechat_open_id = ?", openID).First(&u).Error
	return u, err
}

func (dao *GormUserDAO) FindByPhone(ctx context.Context, phone string) (User, error) {
	var u User
	err := dao.db.WithContext(ctx).Where("phone = ?", phone).First(&u).Error
	return u, err
}

func (dao *GormUserDAO) Insert(ctx context.Context, u User) error {
	now := time.Now()
	// 毫秒数
	u.Ctime = now.UnixMilli()
	u.Utime = now.UnixMilli()

	err := dao.db.WithContext(ctx).Create(&u).Error
	if mysqlErr, ok := err.(*mysql.MySQLError); ok {
		const uniqueConflictsErrNo uint16 = 1062
		if mysqlErr.Number == uniqueConflictsErrNo {
			// 唯一索引冲突，这里只有一个唯一索引，就是邮箱
			return ErrUserDuplicateEmail
		}
	}
	return err
}

func (dao *GormUserDAO) FindById(ctx context.Context, id int64) (User, error) {
	var u User
	err := dao.db.WithContext(ctx).Where("id = ?", id).First(&u).Error
	return u, err
}

// 数据库表的字段
type User struct {
	Id       int64          `gorm:"autoIncrement,primaryKey"`
	Email    sql.NullString `gorm:"type:varchar(100);unique"`
	Password string         `gorm:"type:varchar(100)"`
	Nickname string         `gorm:"type:varchar(100)"`
	Birthday int64
	AboutMe  string `gorm:"type:varchar(200)"`
	// 唯一索引可以有多个空值，但不能有多个""
	Phone sql.NullString `gorm:"type:varchar(100);unique"`

	// 索引的最左匹配原则：
	// 家兔索引在<A,B,C>上，查询<A>、<A,B>、<A,B,C>时会走索引
	// <A,C>会部分使用索引（只用到A列，C列无法使用索引）
	// 查询<B>、<B,C>时不会走索引

	// 如果要创建联合索引，<unionid，openid>，用openid查询时不会走索引
	// 如果是<openid,unionid>，用unionid查询时不会走索引
	// 微信字段
	WechatUnionID sql.NullString `gorm:"unique"`
	WechatOpenID  sql.NullString `gorm:"unique"`

	// 创建时间，毫秒数
	Ctime int64
	// 更新时间，毫秒数
	Utime int64
}
