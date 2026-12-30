package middleware

import (
	"encoding/gob"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
)

// JWT 登录校验中间件（支持公开只读路由 + 可选登录态注入）
type loginJWTMiddlewareBuilder struct {
	paths       []string
	getPrefixes []string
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

// IgnoreGETPrefix 放行指定前缀的只读 GET 请求（如 /articles/pub/:id），同时保持同组下的 POST 点赞/收藏/打赏严格受鉴权保护。
func (l *loginJWTMiddlewareBuilder) IgnoreGETPrefix(prefix string) *loginJWTMiddlewareBuilder {
	l.getPrefixes = append(l.getPrefixes, prefix)
	return l
}

func (l *loginJWTMiddlewareBuilder) tryPopulateOptionalUser(ctx *gin.Context) {
	if l.Handler == nil {
		return
	}
	tokenStr := l.ExtractToken(ctx)
	if tokenStr == "" {
		return
	}
	claims, err := l.ParseAccessToken(tokenStr)
	if err != nil || claims.Id <= 0 {
		return
	}
	if claims.UserAgent != ctx.Request.UserAgent() {
		return
	}
	if l.CheckSession(ctx, claims.Ssid) != nil {
		return
	}
	ctx.Set("users", claims)
}

func (l *loginJWTMiddlewareBuilder) isPublicRoute(ctx *gin.Context) bool {
	reqPath := ctx.Request.URL.Path
	for _, path := range l.paths {
		if reqPath == path {
			return true
		}
	}
	if ctx.Request.Method == http.MethodGet {
		for _, prefix := range l.getPrefixes {
			if prefix != "" && strings.HasPrefix(reqPath, prefix) {
				return true
			}
		}
	}
	return false
}

func (l *loginJWTMiddlewareBuilder) Build() gin.HandlerFunc {
	gob.Register(time.Now())
	return func(ctx *gin.Context) {
		if ctx.Request.Method == http.MethodOptions {
			return
		}
		if l.isPublicRoute(ctx) {
			l.tryPopulateOptionalUser(ctx)
			return
		}
		if l.Handler == nil {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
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
