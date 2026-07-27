package middleware

import (
	"encoding/gob"
	"net/http"
	"time"

	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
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
		// CORS 预检不带鉴权头；若将来中间件顺序变化，避免对 OPTIONS 做 JWT 校验
		if ctx.Request.Method == http.MethodOptions {
			return
		}
		// 不需要登录校验的
		for _, path := range l.paths {
			if ctx.Request.URL.Path == path {
				return
			}
		}
		// 使用 JWT 进行校验
		tokenStr := l.ExtractToken(ctx)
		claims := ijwt.UserClaims{}
		// ParseWithClaims 必须传指针
		token, err := jwt.ParseWithClaims(tokenStr, &claims, func(token *jwt.Token) (interface{}, error) {
			return []byte("TtJfNSDtxB3X8uNU6MtVQaFjuzvBtup5"), nil
		})
		if err != nil {
			// 没有登录
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if !token.Valid || token == nil || claims.Id == 0 {
			// 没有登录
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if claims.UserAgent != ctx.Request.UserAgent() {
			// 安全问题，用户代理不一致
			// 监控，记录日志
			ctx.AbortWithStatus(http.StatusUnauthorized)

			return
		}
		err = l.CheckSession(ctx, claims.Ssid)
		if err != nil {
			// 要么 redis 除了问题，要么用户已经登出
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		ctx.Set("users", claims)

	}
}
