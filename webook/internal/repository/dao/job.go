package dao

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type JobDAO interface {
	Preempt(ctx context.Context) (Job, error)
	Release(ctx context.Context, id int64) error
	UpdateUtime(ctx context.Context, id int64) error
	UpdateNextTime(ctx context.Context, id int64, next time.Time) error
	Stop(ctx context.Context, id int64) error
}

type GORMJobDAO struct {
	db *gorm.DB
}

func (g *GORMJobDAO) UpdateUtime(ctx context.Context, id int64) error {
	return g.db.WithContext(ctx).
		Model(&Job{}).
		Where("id=?", id).
		Updates(map[string]any{
			"utime": time.Now().UnixMilli(),
		}).Error
}

func (g *GORMJobDAO) UpdateNextTime(ctx context.Context, id int64, next time.Time) error {
	return g.db.WithContext(ctx).
		Model(&Job{}).
		Where("id=?", id).
		Updates(map[string]any{
			"next_time": next.UnixMilli(),
		}).Error
}

func (g *GORMJobDAO) Stop(ctx context.Context, id int64) error {
	return g.db.WithContext(ctx).
		Where("id=?", id).Updates(map[string]any{
		"utime":  time.Now().UnixMilli(),
		"status": jobStatusPaused,
	}).Error
}

func (g *GORMJobDAO) Release(ctx context.Context, id int64) error {
	return g.db.WithContext(ctx).
		// TODO 这里需要检测status和version是否匹配，作业

		Where("id=?", id).
		Model(&Job{}).
		Updates(map[string]any{
			"status":  jobStatusWaiting,
			"utime":   time.Now().UnixMilli(),
			"version": gorm.Expr("version + 1"),
		}).Error
}

func (g *GORMJobDAO) Preempt(ctx context.Context) (Job, error) {
	// 高并发下，大部分都是陪跑
	// 比如 很多个 Goroutine 都会查询到同一个任务没有被占用，但是只有一个抢占到，
	// 其他的 Goroutine 就会查询到这个任务被抢占了，然后继续查询下一个任务
	// 比如 n个 goroutine
	// 所有的 goroutine 执行的循环次数加在一起是 1+2+3+...+n = n(n+1)/2
	// 特定的一个 goroutine 最差要循环 n 次
	db := g.db.WithContext(ctx)
	for {
		now := time.Now()
		var j Job
		// 分布式任务调度系统
		// 1. 一次拉一批，一次性取出 100 条任务，然后随机从某一条开始向后抢占
		// 2. 随机偏移量，0-100随机生成一个。兜底：第一轮没有查到偏移量回归到 0
		// 3. 搞一个id 取余分配，每个 goroutine 负责分配 id 为自己 id 取余 10 的任务
		// status = ? AND next_time <= ? AND id%10=? 兜底方案，不取余

		ddl := now.Add(-time.Minute * 3) // 使用Add方法减去3分钟
		err := db.Where(
			"(status = ? AND next_time <= ?) OR (status = ? AND utime < ?)",
			jobStatusWaiting, now, jobStatusRunning, ddl,
		).First(&j).Error
		if err != nil {
			return j, err
		}
		err = db.
			Where("next_time <= ? AND status = ?", now, jobStatusWaiting).
			First(&j).Error
		if err != nil {
			// 没有任务可以抢占
			return Job{}, err
		}
		// 乐观锁，CAS 操作，compare and swap
		res := db.
			Where("id=? AND version=?", j.Id, j.Version).
			Model(&Job{}).
			Updates(map[string]any{
				"status":  jobStatusRunning,
				"utime":   now.Unix(),
				"version": j.Version + 1,
			})
		if res.Error != nil {
			return Job{}, err
		}
		if res.RowsAffected == 0 {
			// 没有抢到，继续抢
			continue
		}
		return j, nil
	}
}

type Job struct {
	Id       int64 `gorm:"primary_key,AUTO_INCREMENT"`
	Cfg      string
	Executor string
	Name     string `gorm:"unique"`
	// 需要区分 那些任务可以抢，哪些任务被占用，哪些任务不会被运行
	Status int

	// 还有就是怎么知道任务已经到时间了
	// 下一次被调度时间
	// next_time <= now && status = 0 可以抢占
	NextTime int64 `gorm:"index"`
	// cron 表达式
	Cron    string
	Version int
	CTime   int64
	UTime   int64
}

const (
	jobStatusWaiting = iota
	// 被抢占了
	jobStatusRunning
	// 被暂停了
	jobStatusPaused
)
