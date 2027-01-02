package repository

import (
	"context"
	"errors"

	"github.com/webook-project/webook/webook/interactive/domain"
	"github.com/webook-project/webook/webook/interactive/repository/cache"
	"github.com/webook-project/webook/webook/interactive/repository/dao"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/ecodeclub/ekit/slice"
)

type InteractiveRepository interface {
	IncrReadCnt(ctx context.Context,
		biz string, bizId int64) error
	BatchIncrReadCnt(ctx context.Context,
		biz []string, bizId []int64) error

	Get(ctx context.Context, biz string, bizId int64) (domain.Interactive, error)
	IncrLike(ctx context.Context, biz string, bizId int64, uid int64) error
	DecrLike(ctx context.Context, biz string, bizId int64, uid int64) error
	AddCollectionItem(ctx context.Context, biz string, bizId int64, cid int64, uid int64) error
	RemoveCollectionItem(ctx context.Context, biz string, bizId int64, uid int64) error
	Liked(ctx context.Context, biz string, bizId int64, uid int64) (bool, error)
	Collected(ctx context.Context, biz string, bizId int64, uid int64) (bool, error)
	AddRecord(ctx context.Context, aid int64, uid int64) error
	GetByIds(ctx context.Context, biz string, ids []int64) ([]domain.Interactive, error)
}

type CachedReadCntRepository struct {
	cache cache.InteractiveCache
	dao   dao.InteractiveDAO
	l     logger.LoggerV1
}

func (c *CachedReadCntRepository) AddRecord(ctx context.Context, aid int64, uid int64) error {
	//TODO implement me
	panic("implement me")
}

func (c *CachedReadCntRepository) GetByIds(ctx context.Context, biz string, ids []int64) ([]domain.Interactive, error) {
	vals, err := c.dao.GetByIds(ctx, biz, ids)
	if err != nil {
		return nil, err
	}
	return slice.Map[dao.Interactive, domain.Interactive](vals,
		func(idx int, src dao.Interactive) domain.Interactive {
			return c.toDomain(src)
		}), nil
}

func (c *CachedReadCntRepository) Liked(ctx context.Context, biz string, id int64, uid int64) (bool, error) {
	_, err := c.dao.GetLikeInfo(ctx, biz, id, uid)
	switch err {
	case nil:
		return true, nil
	case dao.ErrDataNotFound:
		return false, nil
	default:
		return false, err
	}
}

func (c *CachedReadCntRepository) Collected(ctx context.Context, biz string, id int64, uid int64) (bool, error) {
	_, err := c.dao.GetCollectionInfo(ctx, biz, id, uid)
	switch err {
	case nil:
		return true, nil
	case dao.ErrDataNotFound:
		return false, nil
	default:
		return false, err
	}
}

func (c *CachedReadCntRepository) IncrLike(ctx context.Context,
	biz string, bizId int64, uid int64) error {
	changed, err := c.dao.InsertLikeInfo(ctx, biz, bizId, uid)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	// 这两个操作可以考虑合并为一个操作
	err = c.cache.IncrLikeCntIfPresent(ctx, biz, bizId)
	if err != nil && !errors.Is(err, cache.ErrKeyNotExist) {
		return err
	}
	err = c.cache.IncrRankingIfPresent(ctx, biz, bizId)
	if err == cache.RankingUpdateErr {
		// 这是一个可选的，跟你的模型有关
		val, err := c.dao.Get(ctx, biz, bizId)
		if err != nil {
			return err
		}
		return c.cache.SetRankingScore(ctx, biz, bizId, val.LikeCnt)
	}
	return err
}

func (c *CachedReadCntRepository) LikeTop(ctx context.Context, biz string) ([]domain.Interactive, error) {
	return c.cache.LikeTop(ctx, biz)
}

func (c *CachedReadCntRepository) DecrLike(ctx context.Context,
	biz string, bizId int64, uid int64) error {
	changed, err := c.dao.DeleteLikeInfo(ctx, biz, bizId, uid)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	err = c.cache.DecrLikeCntIfPresent(ctx, biz, bizId)
	if err != nil && !errors.Is(err, cache.ErrKeyNotExist) {
		return err
	}
	return nil
}

func (c *CachedReadCntRepository) IncrReadCnt(ctx context.Context, biz string, bizId int64) error {
	err := c.dao.IncrReadCnt(ctx, biz, bizId)
	if err != nil {
		return err
	}
	err = c.cache.IncrReadCntIfPresent(ctx, biz, bizId)
	// 屏蔽掉缓存不存在的错误
	if err != nil && !errors.Is(err, cache.ErrKeyNotExist) {
		return err
	}
	return nil
}

func (c *CachedReadCntRepository) BatchIncrReadCnt(ctx context.Context,
	bizs []string, bizIds []int64) error {
	err := c.dao.BatchIncrReadCnt(ctx, bizs, bizIds)
	if err != nil {
		return err
	}
	for i := 0; i < len(bizs) && i < len(bizIds); i++ {
		if er := c.cache.IncrReadCntIfPresent(ctx, bizs[i], bizIds[i]); er != nil && !errors.Is(er, cache.ErrKeyNotExist) {
			if c.l != nil {
				c.l.Error("批量更新阅读量缓存失败",
					logger.String("biz", bizs[i]),
					logger.Int64("bizId", bizIds[i]),
					logger.Error(er))
			}
		}
	}
	return nil
}

func (c *CachedReadCntRepository) AddCollectionItem(ctx context.Context,
	biz string, bizId, cid, uid int64) error {
	err := c.dao.InsertCollectionBiz(ctx, dao.UserCollectionBiz{
		Biz:   biz,
		Cid:   cid,
		BizId: bizId,
		Uid:   uid,
	})
	if err != nil {
		return err
	}
	err = c.cache.IncrCollectCntIfPresent(ctx, biz, bizId)
	if err != nil && !errors.Is(err, cache.ErrKeyNotExist) {
		return err
	}
	return nil
}

func (c *CachedReadCntRepository) RemoveCollectionItem(ctx context.Context,
	biz string, bizId int64, uid int64) error {
	changed, err := c.dao.DeleteCollectionBiz(ctx, biz, bizId, uid)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	err = c.cache.DecrCollectCntIfPresent(ctx, biz, bizId)
	if err != nil && !errors.Is(err, cache.ErrKeyNotExist) {
		return err
	}
	return nil
}

func (c *CachedReadCntRepository) Get(ctx context.Context,
	biz string, bizId int64) (domain.Interactive, error) {
	intr, err := c.cache.Get(ctx, biz, bizId)
	if err == nil {
		// 缓存只缓存了具体的数字，但是没有缓存自身有没有点赞的信息
		// 因为一个人反复刷，重复刷一篇文章是小概率的事情
		// 也就是说，你缓存了某个用户是否点赞的数据，命中率会很低
		return intr, nil
	}
	ie, err := c.dao.Get(ctx, biz, bizId)
	if err == nil {
		res := c.toDomain(ie)
		if er := c.cache.Set(ctx, biz, bizId, res); er != nil {
			c.l.Error("回写缓存失败",
				logger.Int64("bizId", bizId),
				logger.String("biz", biz),
				logger.Error(er))
		}
		return res, nil
	}
	// 互动记录还没建立时，不应该中断主流程（比如刚发布文章后首次查看）。
	if errors.Is(err, dao.ErrDataNotFound) {
		return domain.Interactive{
			Biz:   biz,
			BizID: bizId,
		}, nil
	}
	return domain.Interactive{}, err
}

func (c *CachedReadCntRepository) toDomain(intr dao.Interactive) domain.Interactive {
	return domain.Interactive{
		Biz:        intr.Biz,
		BizID:      intr.BizId,
		LikeCnt:    intr.LikeCnt,
		CollectCnt: intr.CollectCnt,
		ReadCnt:    intr.ReadCnt,
	}
}

func NewCachedInteractiveRepository(dao dao.InteractiveDAO,
	cache cache.InteractiveCache, l logger.LoggerV1) InteractiveRepository {
	return &CachedReadCntRepository{
		dao:   dao,
		cache: cache,
		l:     l,
	}
}
