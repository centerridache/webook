package service

import (
	"context"
	"time"

	"github.com/ecodeclub/ekit/slice"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/tag/domain"
	"github.com/webook-project/webook/webook/tag/events"
	"github.com/webook-project/webook/webook/tag/repository"
)

type TagService interface {
	CreateTag(ctx context.Context, uid int64, name string) (int64, error)
	AttachTags(ctx context.Context, uid int64, biz string, bizId int64, tags []int64) error
	GetTags(ctx context.Context, uid int64) ([]domain.Tag, error)
	GetBizTags(ctx context.Context, uid int64, biz string, bizId int64) ([]domain.Tag, error)
}

type tagService struct {
	repo     repository.TagRepository
	logger   logger.LoggerV1
	producer events.Producer
}

func (svc *tagService) AttachTags(ctx context.Context, uid int64, biz string, bizId int64, tags []int64) error {
	err := svc.repo.BindTagToBiz(ctx, uid, biz, bizId, tags)
	if err != nil {
		return err
	}
	if svc.producer == nil {
		return nil
	}
	baseCtx := context.WithoutCancel(ctx)
	go func() {
		qCtx, qCancel := context.WithTimeout(baseCtx, 2*time.Second)
		ts, qErr := svc.repo.GetTagsById(qCtx, tags)
		qCancel()
		if qErr != nil {
			if svc.logger != nil {
				logger.WithCtx(baseCtx, svc.logger).Error("异步查询绑定标签失败", logger.Error(qErr))
			}
			return
		}
		pCtx, pCancel := context.WithTimeout(baseCtx, 2*time.Second)
		defer pCancel()
		pErr := svc.producer.ProduceSyncEvent(pCtx, events.BizTags{
			Uid:   uid,
			Biz:   biz,
			BizId: bizId,
			Tags: slice.Map(ts, func(idx int, src domain.Tag) string {
				return src.Name
			}),
		})
		if pErr != nil && svc.logger != nil {
			logger.WithCtx(baseCtx, svc.logger).Error("异步发送标签搜索同步事件失败", logger.Error(pErr))
		}
	}()
	return nil
}

func (svc *tagService) GetBizTags(ctx context.Context, uid int64, biz string, bizId int64) ([]domain.Tag, error) {
	return svc.repo.GetBizTags(ctx, uid, biz, bizId)
}

func (svc *tagService) CreateTag(ctx context.Context, uid int64, name string) (int64, error) {
	return svc.repo.CreateTag(ctx, domain.Tag{
		Uid:  uid,
		Name: name,
	})
}

func (svc *tagService) GetTags(ctx context.Context, uid int64) ([]domain.Tag, error) {
	return svc.repo.GetTags(ctx, uid)
}

func NewTagService(repo repository.TagRepository, l logger.LoggerV1) TagService {
	return &tagService{
		repo:   repo,
		logger: l,
	}
}
