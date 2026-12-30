package cache

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	recommendSeenTTL    = 6 * time.Hour
	recommendSeenMaxLen = 600
)

// RecommendSeenStore 记录用户近期在推荐流已曝光或已点开阅读过的文章 ID，实现“已读不重推”。
type RecommendSeenStore interface {
	FilterSeen(ctx context.Context, actorKey string, candidateIDs []int64) (map[int64]bool, error)
	MarkSeen(ctx context.Context, actorKey string, articleIDs []int64) error
	ResetSeen(ctx context.Context, actorKey string) error
}

type RedisRecommendSeenStore struct {
	client redis.Cmdable
	ttl    time.Duration
}

func NewRedisRecommendSeenStore(client redis.Cmdable) RecommendSeenStore {
	return &RedisRecommendSeenStore{
		client: client,
		ttl:    recommendSeenTTL,
	}
}

func (s *RedisRecommendSeenStore) redisKey(actorKey string) string {
	clean := strings.TrimSpace(actorKey)
	if clean == "" {
		clean = "anon:default"
	}
	return fmt.Sprintf("rec:seen:%s", clean)
}

func (s *RedisRecommendSeenStore) FilterSeen(ctx context.Context, actorKey string, candidateIDs []int64) (map[int64]bool, error) {
	res := make(map[int64]bool, len(candidateIDs))
	if s.client == nil || len(candidateIDs) == 0 || strings.TrimSpace(actorKey) == "" {
		return res, nil
	}
	members, err := s.client.SMembers(ctx, s.redisKey(actorKey)).Result()
	if err != nil {
		return res, err
	}
	if len(members) > recommendSeenMaxLen {
		_ = s.client.Del(ctx, s.redisKey(actorKey)).Err()
		return res, nil
	}
	seenSet := make(map[int64]struct{}, len(members))
	for _, m := range members {
		if id, pErr := strconv.ParseInt(m, 10, 64); pErr == nil && id > 0 {
			seenSet[id] = struct{}{}
		}
	}
	for _, cid := range candidateIDs {
		if _, ok := seenSet[cid]; ok {
			res[cid] = true
		}
	}
	return res, nil
}

func (s *RedisRecommendSeenStore) MarkSeen(ctx context.Context, actorKey string, articleIDs []int64) error {
	if s.client == nil || len(articleIDs) == 0 || strings.TrimSpace(actorKey) == "" {
		return nil
	}
	args := make([]any, 0, len(articleIDs))
	for _, id := range articleIDs {
		if id > 0 {
			args = append(args, strconv.FormatInt(id, 10))
		}
	}
	if len(args) == 0 {
		return nil
	}
	key := s.redisKey(actorKey)
	if err := s.client.SAdd(ctx, key, args...).Err(); err != nil {
		return err
	}
	return s.client.Expire(ctx, key, s.ttl).Err()
}

func (s *RedisRecommendSeenStore) ResetSeen(ctx context.Context, actorKey string) error {
	if s.client == nil || strings.TrimSpace(actorKey) == "" {
		return nil
	}
	return s.client.Del(ctx, s.redisKey(actorKey)).Err()
}
