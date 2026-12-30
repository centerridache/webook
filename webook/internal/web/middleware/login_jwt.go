package middleware

import (
	"encoding/gob"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
)

// JWT 登录校验中间件
type loginJWTMiddlewareBuilder struct {
	paths []string
	ijwt.Handler
}

func NewLoginJWTMiddlewareBuilder(jwtHdl ijwt.Handler) *loginJWTMiddlewareBuilder {
	return &loginJWTMiddlewareBuilder{
		Handler: jwtHdl,
	}
}

func (l *loginJWTMiddlewareBuilder) IgnorePaths(path string) *loginJWTMiddlewareBuilder {
	l.paths = append(l.paths, path)
	return l
}

func (l *loginJWTMiddlewareBuilder) Build() gin.HandlerFunc {
	gob.Register(time.Now())
	return func(ctx *gin.Context) {
		if ctx.Request.Method == http.MethodOptions {
			return
		}
		for _, path := range l.paths {
			if ctx.Request.URL.Path == path {
				// 公开路由允许匿名访问；若请求携带了合法 AccessToken，则顺带注入身份以便展示“已关注”等个性化状态。
				if l.Handler != nil {
					if tokenStr := l.ExtractToken(ctx); tokenStr != "" {
						if claims, err := l.ParseAccessToken(tokenStr); err == nil &&
							claims.Id > 0 &&
							claims.UserAgent == ctx.Request.UserAgent() &&
							l.CheckSession(ctx, claims.Ssid) == nil {
							ctx.Set("users", claims)
						}
					}
				}
				return
			}
		}
		tokenStr := l.ExtractToken(ctx)
		claims, err := l.ParseAccessToken(tokenStr)
		if err != nil || claims.Id == 0 {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if claims.UserAgent != ctx.Request.UserAgent() {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if err = l.CheckSession(ctx, claims.Ssid); err != nil {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		ctx.Set("users", claims)
	}
}
