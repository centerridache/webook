package service

import (
	"context"
	"fmt"
	"time"

	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/repository"
)

const (
	CommentEventName = "comment_event"
)

type CommentEventHandler struct {
	repo repository.FeedEventRepo
}

func NewCommentEventHandler(repo repository.FeedEventRepo) Handler {
	return &CommentEventHandler{
		repo: repo,
	}
}

func (c *CommentEventHandler) FindFeedEvents(ctx context.Context, uid, timestamp, limit int64) ([]domain.FeedEvent, error) {
	return c.repo.FindPushEventsWithTyp(ctx, CommentEventName, uid, timestamp, limit)
}

// CreateFeedEvent 写入评论/回复通知事件到收件箱（PushEvent）。
// ext 需包含 recipient（接收人 UID）、commenter、bizId、biz、snippet、is_reply 等字段。
func (c *CommentEventHandler) CreateFeedEvent(ctx context.Context, ext domain.ExtendFields) error {
	recipient, err := ext.Get("recipient").AsInt64()
	if err != nil {
		return err
	}
	if recipient <= 0 {
		return fmt.Errorf("invalid comment event recipient: %d", recipient)
	}
	return c.repo.CreatePushEvents(ctx, []domain.FeedEvent{{
		Uid:   recipient,
		Type:  CommentEventName,
		Ctime: time.Now(),
		Ext:   ext,
	}})
}
