package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const noticeUnreadTTL = 30 * 24 * time.Hour

// NoticeUnreadStore 记录用户互动通知（点赞/关注/评论回复）的未读计数。
type NoticeUnreadStore interface {
	Incr(ctx context.Context, uid int64) error
	Get(ctx context.Context, uid int64) (int64, error)
	Clear(ctx context.Context, uid int64) error
}

type RedisNoticeUnreadStore struct {
	client redis.Cmdable
	ttl    time.Duration
}

func NewRedisNoticeUnreadStore(cmd redis.Cmdable) NoticeUnreadStore {
	return &RedisNoticeUnreadStore{
		client: cmd,
		ttl:    noticeUnreadTTL,
	}
}

func (s *RedisNoticeUnreadStore) redisKey(uid int64) string {
	return fmt.Sprintf("feed:notice:unread:%d", uid)
}

func (s *RedisNoticeUnreadStore) Incr(ctx context.Context, uid int64) error {
	if s.client == nil || uid <= 0 {
		return nil
	}
	key := s.redisKey(uid)
	if err := s.client.Incr(ctx, key).Err(); err != nil {
		return err
	}
	return s.client.Expire(ctx, key, s.ttl).Err()
}

func (s *RedisNoticeUnreadStore) Get(ctx context.Context, uid int64) (int64, error) {
	if s.client == nil || uid <= 0 {
		return 0, nil
	}
	val, err := s.client.Get(ctx, s.redisKey(uid)).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if val < 0 {
		return 0, nil
	}
	return val, nil
}

func (s *RedisNoticeUnreadStore) Clear(ctx context.Context, uid int64) error {
	if s.client == nil || uid <= 0 {
		return nil
	}
	return s.client.Del(ctx, s.redisKey(uid)).Err()
}
