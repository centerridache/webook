package fixer

import (
	"context"
	"errors"

	"github.com/webook-project/webook/webook/pkg/migrator"
	"github.com/webook-project/webook/webook/pkg/migrator/events"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Fixer[T migrator.Entity] struct {
	base    *gorm.DB
	target  *gorm.DB
	columns []string
}

// 最一了百了的写法
// 不管三七二十一，我TM直接覆盖
// 把 event 当成一个触发器，不依赖的 event 的具体内容（ID 必须不可变）
// 修复这里，也改成批量？？
// TODO 改成批量
func (f *Fixer[T]) Fix(ctx context.Context, evt events.InconsistentEvent) error {
	var t T
	err := f.base.WithContext(ctx).
		Where("id =?", evt.ID).First(&t).Error
	switch err {
	case nil:
		// base 有数据
		// 修复数据的时候，可以考虑增加 WHERE base.utime >= target.utime
		// utime 用不了，就看有没有version 之类的，或者能够判定数据新老的
		return f.target.WithContext(ctx).
			Clauses(clause.OnConflict{
				DoUpdates: clause.AssignmentColumns(f.columns),
			}).Create(&t).Error
	case gorm.ErrRecordNotFound:
		// base 没了
		return f.target.WithContext(ctx).
			Where("id=?", evt.ID).Delete(&t).Error
	default:
		return err
	}
}

// 一定要抓住，base 在校验时候的数据，到你修复的时候就变了
func (f *Fixer[T]) FixV2(ctx context.Context, evt events.InconsistentEvent) error {
	switch evt.Type {
	case events.InconsistentEventTypeTargetMissing:
		// 目标表缺失，需要从源表复制数据，需要插入
		var t T
		err := f.base.WithContext(ctx).
			Where("id = ?", evt.ID).
			First(&t).Error
		switch err {
		case gorm.ErrRecordNotFound:
			// base 也删除了这条数据，或者说也没有这条数据
			return nil
		case nil:
			return f.target.WithContext(ctx).Create(&t).Error
		default:
			return err
		}
	case events.InconsistentEventTypeUnequal:
		var t T
		err := f.base.WithContext(ctx).
			Where("id = ?", evt.ID).
			First(&t).Error
		switch err {
		case gorm.ErrRecordNotFound:
			// base 已删除，target 需要删除这个数据
			return f.target.WithContext(ctx).
				Where("id = ?", evt.ID).Delete(&t).Error
		case nil:
			return f.target.WithContext(ctx).Updates(&t).Error
		default:
			return err
		}
	case events.InconsistentEventTypeBaseMissing:
		return f.target.WithContext(ctx).
			Where("id = ?", evt.ID).Delete(new(T)).Error
	default:
		return errors.New("unknown event")
	}
}

// base 和 target 在校验时候的数据，到你修复的时候就变了
func (f *Fixer[T]) FixV1(ctx context.Context, evt events.InconsistentEvent) error {
	switch evt.Type {
	case events.InconsistentEventTypeTargetMissing,
		events.InconsistentEventTypeUnequal:
		// 目标表缺失，需要从源表复制数据，需要插入
		var t T
		err := f.base.WithContext(ctx).
			Where("id = ?", evt.ID).
			First(&t).Error
		switch err {
		case gorm.ErrRecordNotFound:
			// base 也删除了这条数据，或者说也没有这条数据
			return f.target.WithContext(ctx).
				Where("id = ?", evt.ID).Delete(new(T)).Error
		case nil:
			return f.target.Clauses(clause.OnConflict{
				DoUpdates: clause.AssignmentColumns(f.columns),
			}).Create(&t).Error
		default:
			return err
		}
	case events.InconsistentEventTypeBaseMissing:
		return f.target.WithContext(ctx).
			Where("id = ?", evt.ID).Delete(new(T)).Error
	default:
		return errors.New("unknown event")
	}
}
