package dao

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type GORMFollowRelationDAO struct {
	db *gorm.DB
}

func (g *GORMFollowRelationDAO) CntFollower(ctx context.Context, uid int64) (int64, error) {
	var res int64
	err := g.db.WithContext(ctx).
		Model(&FollowRelation{}).
		Select("count(follower)").
		// 我这个怎么办？
		// 考虑在 followee 上创建一个索引（followee, status)
		// <followee, follower> 行不行？
		Where("followee = ? AND (status = ? OR status = ?)",
			uid, FollowRelationStatusUnknown, FollowRelationStatusActive).Count(&res).Error
	return res, err
}

func (g *GORMFollowRelationDAO) CntFollowee(ctx context.Context, uid int64) (int64, error) {
	var res int64
	err := g.db.WithContext(ctx).
		Model(&FollowRelation{}).
		Select("count(followee)").
		// 我在这里，能利用到 <follower, followee> 的联合唯一索引
		Where("follower = ? AND (status = ? OR status = ?)",
			uid, FollowRelationStatusUnknown, FollowRelationStatusActive).Count(&res).Error
	return res, err
}

func (g *GORMFollowRelationDAO) UpdateStatus(ctx context.Context, followee int64, follower int64, status uint8) (bool, error) {
	now := time.Now().UnixMilli()
	res := g.db.WithContext(ctx).
		Model(&FollowRelation{}).
		Where("follower = ? AND followee = ? AND status != ?", follower, followee, status).
		Updates(map[string]any{
			"status": status,
			"utime":  now,
		})
	return res.RowsAffected > 0, res.Error
}

func (g *GORMFollowRelationDAO) FollowerRelationList(ctx context.Context,
	followee, offset, limit int64) ([]FollowRelation, error) {
	var res []FollowRelation
	if limit <= 0 {
		limit = 1000
	}
	err := g.db.WithContext(ctx).Select("follower, followee").
		Where("followee = ? AND (status = ? OR status = ?)",
			followee, FollowRelationStatusUnknown, FollowRelationStatusActive).
		Offset(int(offset)).Limit(int(limit)).
		Find(&res).Error
	return res, err
}

func (g *GORMFollowRelationDAO) FollowRelationList(ctx context.Context,
	follower, offset, limit int64) ([]FollowRelation, error) {
	var res []FollowRelation
	// 这样就达成了覆盖索引的效果
	err := g.db.WithContext(ctx).Select("follower, followee").
		// 这个查询要求我们要在 follower 上创建一个索引，或者 <follower, followee> 联合唯一索引
		// 进一步考虑，将 status 也加入索引
		Where("follower = ? AND (status = ? OR status = ?)",
			follower, FollowRelationStatusUnknown, FollowRelationStatusActive).
		Offset(int(offset)).Limit(int(limit)).
		Find(&res).Error
	return res, err
}

func (g *GORMFollowRelationDAO) FollowRelationDetail(ctx context.Context, follower int64, followee int64) (FollowRelation, error) {
	var res FollowRelation
	err := g.db.WithContext(ctx).Where(
		"follower = ? AND followee = ? AND (status = ? OR status = ?)",
		follower, followee, FollowRelationStatusUnknown, FollowRelationStatusActive,
	).First(&res).Error
	return res, err
}

func (g *GORMFollowRelationDAO) CreateFollowRelation(ctx context.Context, f FollowRelation) (bool, error) {
	now := time.Now().UnixMilli()
	f.Utime = now
	f.Ctime = now
	f.Status = FollowRelationStatusActive
	var changed bool
	err := g.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 若历史存在已取消的关注记录，将其重新激活
		res := tx.Model(&FollowRelation{}).
			Where("follower = ? AND followee = ? AND status = ?",
				f.Follower, f.Followee, FollowRelationStatusInactive).
			Updates(map[string]any{
				"utime":  now,
				"status": FollowRelationStatusActive,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			changed = true
			return nil
		}
		// 2. 尝试首次插入；若已存在有效关注记录则冲突忽略，避免重复关注导致计数漂移
		res = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&f)
		if res.Error != nil {
			return res.Error
		}
		changed = res.RowsAffected > 0
		return nil
	})
	return changed, err
}

func NewGORMFollowRelationDAO(db *gorm.DB) FollowRelationDao {
	return &GORMFollowRelationDAO{
		db: db,
	}
}
