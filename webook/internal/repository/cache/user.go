package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/redis/go-redis/v9"
)

var ErrUserNotFound = errors.New("user不存在")
var ErrKeyNotExist = redis.Nil

type UserCache interface {
	Get(ctx context.Context, id int64) (domain.User, error)
	Set(ctx context.Context, u domain.User) error
	Delete(ctx context.Context, id int64) error
}

type RedisUserCache struct {
	// 传单机redis可以
	// 传集群redis也可以
	client redis.Cmdable
	// 缓存过期时间
	expiration time.Duration
}

// A 用到了 B ，B一定是接口
// A 用到了 B ，A 一定是字段
// A 用到了 B ，A 绝对不初始化 B，而是外面注入
func NewRedisUserCache(client redis.Cmdable) UserCache {
	return &RedisUserCache{
		client:     client,
		expiration: time.Minute * 15,
	}
}

// 只要 error 为nil ，就认为缓存里面有数据
// 如果没有的话，返回一个特定的 error
func (cache *RedisUserCache) Get(ctx context.Context, id int64) (domain.User, error) {
	//ctx = context.WithValue(ctx, "biz", "user")
	key := cache.key(id)
	// 从redis中获取用户信息
	val, err := cache.client.Get(ctx, key).Bytes()
	if err != nil {
		return domain.User{}, err
	}
	var u domain.User
	err = json.Unmarshal(val, &u)
	return u, err
}

func (cache *RedisUserCache) Set(ctx context.Context, u domain.User) error {
	val, err := json.Marshal(u)
	if err != nil {
		return err
	}
	// 这里的key可以用用户id,也可以用nyuser,这里用nyuser
	return cache.client.Set(ctx, cache.key(u.Id), val, cache.expiration).Err()
}

func (cache *RedisUserCache) Delete(ctx context.Context, id int64) error {
	return cache.client.Del(ctx, cache.key(id)).Err()
}

func (cache *RedisUserCache) key(id int64) string {
	return fmt.Sprintf("user:info:%d", id)
}
