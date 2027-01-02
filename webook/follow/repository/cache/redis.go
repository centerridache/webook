package cache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/webook-project/webook/webook/follow/domain"
)

var ErrKeyNotExist = redis.Nil

const luaIncrStaticsFieldIfPresent = `
if redis.call("EXISTS", KEYS[1]) == 1 then
	redis.call("HINCRBY", KEYS[1], ARGV[1], tonumber(ARGV[2]))
	return 1
end
return 0
`

type RedisFollowCache struct {
	client     redis.Cmdable
	expiration time.Duration
}

const (
	// 被多少人关注
	fieldFollowerCnt = "follower_cnt"
	// 关注了多少人
	fieldFolloweeCnt = "followee_cnt"
)

func (r *RedisFollowCache) Follow(ctx context.Context, follower, followee int64) error {
	return r.updateStaticsInfo(ctx, follower, followee, 1)
}

func (r *RedisFollowCache) CancelFollow(ctx context.Context, follower, followee int64) error {
	return r.updateStaticsInfo(ctx, follower, followee, -1)
}

// updateStaticsInfo 仅在统计哈希 key 已存在时执行 HINCRBY，避免冷缓存被写入残缺 hash。
func (r *RedisFollowCache) updateStaticsInfo(ctx context.Context, follower, followee int64, delta int64) error {
	if err := r.client.Eval(ctx, luaIncrStaticsFieldIfPresent,
		[]string{r.staticsKey(follower)}, fieldFolloweeCnt, delta).Err(); err != nil {
		return err
	}
	return r.client.Eval(ctx, luaIncrStaticsFieldIfPresent,
		[]string{r.staticsKey(followee)}, fieldFollowerCnt, delta).Err()
}

func (r *RedisFollowCache) StaticsInfo(ctx context.Context, uid int64) (domain.FollowStatics, error) {
	data, err := r.client.HGetAll(ctx, r.staticsKey(uid)).Result()
	if err != nil {
		return domain.FollowStatics{}, err
	}
	// 也认为没有数据
	if len(data) == 0 {
		return domain.FollowStatics{}, ErrKeyNotExist
	}
	// 理论上来说，这里不可能有 error
	followerCnt, _ := strconv.ParseInt(data[fieldFollowerCnt], 10, 64)
	followeeCnt, _ := strconv.ParseInt(data[fieldFolloweeCnt], 10, 64)
	return domain.FollowStatics{
		Followees: followeeCnt,
		Followers: followerCnt,
	}, nil
}

func (r *RedisFollowCache) SetStaticsInfo(ctx context.Context, uid int64, statics domain.FollowStatics) error {
	key := r.staticsKey(uid)
	if err := r.client.HMSet(ctx, key, fieldFolloweeCnt, statics.Followees, fieldFollowerCnt, statics.Followers).Err(); err != nil {
		return err
	}
	return r.client.Expire(ctx, key, r.expiration).Err()
}

func (r *RedisFollowCache) staticsKey(uid int64) string {
	return fmt.Sprintf("follow:statics:%d", uid)
}

func NewRedisFollowCache(client redis.Cmdable) FollowCache {
	return &RedisFollowCache{
		client:     client,
		expiration: 24 * time.Hour,
	}
}
