package repository

import (
	"context"
	"errors"

	"github.com/webook-project/webook/webook/follow/domain"
	"github.com/webook-project/webook/webook/follow/repository/cache"
	"github.com/webook-project/webook/webook/follow/repository/dao"
	"github.com/webook-project/webook/webook/pkg/logger"
	"gorm.io/gorm"
)

// ErrFollowRelationNotFound 表示两人之间没有有效关注关系（正常业务态，非系统故障）。
var ErrFollowRelationNotFound = errors.New("follow relation not found")

type FollowRepository interface {
	// GetFollowee 获取某人的关注列表
	GetFollowee(ctx context.Context, follower, offset, limit int64) ([]domain.FollowRelation, error)
	// GetFollower 获取某人的粉丝列表
	GetFollower(ctx context.Context, followee, offset, limit int64) ([]domain.FollowRelation, error)
	// FollowInfo 查看关注人的详情
	FollowInfo(ctx context.Context, follower int64, followee int64) (domain.FollowRelation, error)
	// AddFollowRelation 创建关注关系
	AddFollowRelation(ctx context.Context, f domain.FollowRelation) error
	// InactiveFollowRelation 取消关注
	InactiveFollowRelation(ctx context.Context, follower int64, followee int64) error
	GetFollowStatics(ctx context.Context, uid int64) (domain.FollowStatics, error)
}

type CachedRelationRepository struct {
	dao   dao.FollowRelationDao
	cache cache.FollowCache
	l     logger.LoggerV1
}

func (d *CachedRelationRepository) GetFollowStatics(ctx context.Context, uid int64) (domain.FollowStatics, error) {
	// 快路径
	res, err := d.cache.StaticsInfo(ctx, uid)
	if err == nil {
		return res, err
	}
	// 慢路径
	res.Followers, err = d.dao.CntFollower(ctx, uid)
	if err != nil {
		return res, err
	}
	res.Followees, err = d.dao.CntFollowee(ctx, uid)
	if err != nil {
		return res, err
	}
	err = d.cache.SetStaticsInfo(ctx, uid, res)
	if err != nil {
		// 这里记录日志
		d.l.Error("缓存关注统计信息失败",
			logger.Error(err),
			logger.Int64("uid", uid))
	}
	return res, nil
}

func (d *CachedRelationRepository) InactiveFollowRelation(ctx context.Context, follower int64, followee int64) error {
	changed, err := d.dao.UpdateStatus(ctx, followee, follower, dao.FollowRelationStatusInactive)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	err = d.cache.CancelFollow(ctx, follower, followee)
	if err != nil && d.l != nil {
		// 缓存是可降级路径：关系已落库，不因为缓存失败阻断用户取消关注
		d.l.Error("取消关注后更新缓存失败",
			logger.Error(err),
			logger.Int64("follower", follower),
			logger.Int64("followee", followee))
	}
	return nil
}

func (d *CachedRelationRepository) GetFollower(ctx context.Context, followee, offset, limit int64) ([]domain.FollowRelation, error) {
	followerList, err := d.dao.FollowerRelationList(ctx, followee, offset, limit)
	if err != nil {
		return nil, err
	}
	return d.genFollowRelationList(followerList), nil
}

func (d *CachedRelationRepository) GetFollowee(ctx context.Context, follower, offset, limit int64) ([]domain.FollowRelation, error) {
	// 你要做缓存，撑死了就是缓存第一页
	// 缓存命中率贼低
	followerList, err := d.dao.FollowRelationList(ctx, follower, offset, limit)
	if err != nil {
		return nil, err
	}
	return d.genFollowRelationList(followerList), nil
}

func (d *CachedRelationRepository) genFollowRelationList(followerList []dao.FollowRelation) []domain.FollowRelation {
	res := make([]domain.FollowRelation, 0, len(followerList))
	for _, c := range followerList {
		res = append(res, d.toDomain(c))
	}
	return res
}

func (d *CachedRelationRepository) FollowInfo(ctx context.Context, follower int64, followee int64) (domain.FollowRelation, error) {
	c, err := d.dao.FollowRelationDetail(ctx, follower, followee)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.FollowRelation{}, ErrFollowRelationNotFound
		}
		return domain.FollowRelation{}, err
	}
	return d.toDomain(c), nil
}

func (d *CachedRelationRepository) AddFollowRelation(ctx context.Context, c domain.FollowRelation) error {
	changed, err := d.dao.CreateFollowRelation(ctx, d.toEntity(c))
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	// 这里要更新在 Redis 上的缓存计数，对于 A 关注了 B 来说，这里要增加 A 的 followee 的数量
	// 同时要增加 B 的 follower 的数量
	return d.cache.Follow(ctx, c.Follower, c.Followee)
}

func (d *CachedRelationRepository) toDomain(fr dao.FollowRelation) domain.FollowRelation {
	return domain.FollowRelation{
		Followee: fr.Followee,
		Follower: fr.Follower,
	}
}

func (d *CachedRelationRepository) toEntity(c domain.FollowRelation) dao.FollowRelation {
	return dao.FollowRelation{
		Followee: c.Followee,
		Follower: c.Follower,
	}
}

func NewFollowRelationRepository(dao dao.FollowRelationDao,
	cache cache.FollowCache, l logger.LoggerV1) FollowRepository {
	return &CachedRelationRepository{
		dao:   dao,
		cache: cache,
		l:     l,
	}
}
