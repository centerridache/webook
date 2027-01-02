package dao

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AccountGORMDAO struct {
	db *gorm.DB
}

func NewCreditGORMDAO(db *gorm.DB) AccountDAO {
	return &AccountGORMDAO{db: db}
}

// AddActivities 一次业务里面的相关账号的余额变动
func (c *AccountGORMDAO) AddActivities(ctx context.Context, activities ...AccountActivity) error {
	if len(activities) == 0 {
		return nil
	}
	// 这里应该是一个事务
	// 同一个业务，牵涉到了多个账号，你必然是要求，要么全部成功，要么全部失败，不然就会出于中间状态
	return c.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先批量插入流水，利用唯一索引 (biz, biz_id, uid, account, account_type) 实现幂等
		if err := tx.Create(activities).Error; err != nil {
			if isDuplicateErr(err) {
				return nil
			}
			return err
		}
		// 修改余额
		now := time.Now().UnixMilli()
		for _, act := range activities {
			// 正常来说，你在一个平台注册的时候，
			// 后面的这些支撑系统，都会提前给你准备好账号
			err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "uid"},
					{Name: "account"},
					{Name: "type"},
					{Name: "currency"},
				},
				DoUpdates: clause.Assignments(map[string]any{
					// 记账，如果是减少呢？
					"balance": gorm.Expr("`balance` + ?", act.Amount),
					"utime":   now,
				}),
			}).Create(&Account{
				Uid:      act.Uid,
				Account:  act.Account,
				Type:     act.AccountType,
				Balance:  act.Amount,
				Currency: act.Currency,
				Ctime:    now,
				Utime:    now,
			}).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func isDuplicateErr(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "Duplicate entry")
}
