package service

import (
	"context"

	"github.com/webook-project/webook/webook/feed/domain"
)

// FeedService 负责处理业务公共的部分
// 并且负责找出 handler 来处理业务的个性部分
type FeedService interface {
	CreateFeedEvent(ctx context.Context, feed domain.FeedEvent) error
	GetFeedEventList(ctx context.Context, uid, timestamp, limit int64) ([]domain.FeedEvent, error)
}

// Handler 具体业务处理逻辑
// 根据 type 来分，type是天然标记了那个业务的类型
type Handler interface {
	CreateFeedEvent(ctx context.Context, ext domain.ExtendFields) error
	FindFeedEvents(ctx context.Context, uid, timestamp, limit int64) ([]domain.FeedEvent, error)
}
