package dao

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/reward/domain"
	"gorm.io/gorm"
)

type RewardGORMDAO struct {
	db *gorm.DB
}

func (dao *RewardGORMDAO) UpdateStatus(ctx context.Context, rid int64, status uint8) error {
	return dao.db.WithContext(ctx).
		Model(&Reward{}).
		Where("id = ? AND status = ?", rid, uint8(domain.RewardStatusInit)).
		Updates(map[string]any{
			"status": status,
			"utime":  time.Now().UnixMilli(),
		}).Error
}

func (dao *RewardGORMDAO) GetReward(ctx context.Context, rid int64) (Reward, error) {
	// 通过 uid 来判定是自己的打赏，防止黑客捞数据
	var r Reward
	err := dao.db.WithContext(ctx).
		Where("id = ? ", rid).
		First(&r).Error
	return r, err
}

func (dao *RewardGORMDAO) Insert(ctx context.Context, r Reward) (int64, error) {
	now := time.Now().UnixMilli()
	r.Ctime = now
	r.Utime = now
	err := dao.db.WithContext(ctx).Create(&r).Error
	return r.Id, err
}

func NewRewardGORMDAO(db *gorm.DB) RewardDAO {
	return &RewardGORMDAO{db: db}
}
