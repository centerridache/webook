package cache

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

//go:embed lua/set_code.lua
var luaSetCode string

//go:embed lua/verify_code.lua
var luaVerifyCode string
var (
	ErrCodeSendTooMany        = errors.New("发送过于频繁")
	ErrCodeVerifyTooManyTimes = errors.New("验证过于频繁")
	ErrUnknownForCode         = errors.New("未知错误，一般不会出现")
)

type CodeCache interface {
	Verify(ctx context.Context, biz string, phone string, inputCode string) (bool, error)
	Set(ctx context.Context, biz string, phone string, code string) error
}

type RedisCodeCache struct {
	client redis.Cmdable
}

func NewRedisCodeCache(client redis.Cmdable) CodeCache {
	return &RedisCodeCache{client: client}
}

func (c *RedisCodeCache) Set(ctx context.Context, biz string, phone string, code string) error {
	res, err := c.client.Eval(ctx, luaSetCode, []string{c.key(biz, phone)}, code).Int()
	if err != nil {
		return err
	}
	switch res {
	// 没有问题
	case 0:

		return nil
	// 发送太频繁
	case -1:
		return ErrCodeSendTooMany
	// 系统错误
	default:
		return errors.New("系统错误")
	}
}

func (c *RedisCodeCache) Verify(ctx context.Context, biz string, phone string, inputCode string) (bool, error) {
	res, err := c.client.Eval(ctx, luaVerifyCode, []string{c.key(biz, phone)}, inputCode).Int()
	if err != nil {
		return false, err
	}
	switch res {
	// 没有问题
	case 0:
		return true, nil
	// 发送太频繁
	case -1:
		zap.L().Warn("验证码验证过于频繁",
			zap.String("biz", biz),
			zap.String("phone", phone))

		return false, ErrCodeVerifyTooManyTimes
	// 系统错误
	case -2:
		return false, nil
	default:
		return false, ErrUnknownForCode
	}
}

func (c *RedisCodeCache) key(biz string, phone string) string {
	return fmt.Sprintf("phone_code:%s:%s", biz, phone)
}
