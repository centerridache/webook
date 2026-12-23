package ratelimit

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/webook-project/webook/webook/pkg/ratelimit"
	"go.uber.org/zap"
)

type Builder struct {
	prefix     string
	limiter    ratelimit.Limiter
	matchPaths map[string]struct{}
}

func NewBuilder(limiter ratelimit.Limiter) *Builder {
	return &Builder{
		limiter: limiter,
		prefix:  "ip-limiter",
	}
}

func (b *Builder) Prefix(prefix string) *Builder {
	b.prefix = prefix
	return b
}

// OnlyPaths 仅对指定路径启用该限流器（例如短信/邮箱验证码或 AI 审核接口）；未配置时对全部非 OPTIONS 请求生效。
func (b *Builder) OnlyPaths(paths ...string) *Builder {
	if b.matchPaths == nil {
		b.matchPaths = make(map[string]struct{}, len(paths))
	}
	for _, p := range paths {
		b.matchPaths[p] = struct{}{}
	}
	return b
}

func (b *Builder) Build() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Method == http.MethodOptions || b.limiter == nil {
			ctx.Next()
			return
		}
		if len(b.matchPaths) > 0 {
			if _, ok := b.matchPaths[ctx.Request.URL.Path]; !ok {
				ctx.Next()
				return
			}
		}
		limited, err := b.limit(ctx)
		if err != nil {
			// Redis 瞬时抖动降级放行并记录告警日志，避免单点故障阻断全部正常流量
			zap.L().Error("限流器检查异常，已降级放行", zap.Error(err), zap.String("prefix", b.prefix))
			ctx.Next()
			return
		}
		if limited {
			ctx.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"code": 4,
				"msg":  "请求过于频繁，请稍后再试",
			})
			return
		}
		ctx.Next()
	}
}

func (b *Builder) limit(ctx *gin.Context) (bool, error) {
	key := fmt.Sprintf("%s:%s", b.prefix, ctx.ClientIP())
	return b.limiter.Limit(ctx.Request.Context(), key)
}
