package ratelimit

import "context"

type Limiter interface {
	// Limited 判断是否限流，key是限流对象
	// bool 表示是否限流,true 表示限流
	// error 表示限制器本身是否有错误
	Limit(ctx context.Context, key string) (bool, error)
}
