package middleware

import (
	"encoding/gob"
	"net/http"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type loginMiddlewareBuilder struct {
	paths []string
}

func NewLoginMiddlewareBuilder() *loginMiddlewareBuilder {
	return &loginMiddlewareBuilder{}
}

func (l *loginMiddlewareBuilder) IgnorePaths(path string) *loginMiddlewareBuilder {
	l.paths = append(l.paths, path)
	return l
}

func (l *loginMiddlewareBuilder) Build() gin.HandlerFunc {
	gob.Register(time.Now())
	return func(ctx *gin.Context) {
		// 不需要登录校验的
		for _, path := range l.paths {
			if ctx.Request.URL.Path == path {
				return
			}
		}
		// 有些东西不需要登录校验，第二种写法
		//if ctx.Request.URL.Path == "/users/login" ||
		//	ctx.Request.URL.Path == "/users/register" {
		//	return
		//}
		sess := sessions.Default(ctx)
		id := sess.Get("userId")

		if id == nil {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		// 在这里进行刷新 token
		now := time.Now()
		updateTime := sess.Get("update_time") // 拿到上一次的更新时间
		sess.Set("userId", id)
		sess.Options(sessions.Options{
			MaxAge: 60,
		})
		if updateTime == nil {
			// 第一次登录，还没有刷新过
			sess.Set("update_time", now)
			sess.Save()
			return
		}

		// TODO 官方并未给出刷新的方法，后续写一个插件实现刷新
		
		// 检查是否需要刷新 token
		updateTimeVal, _ := updateTime.(time.Time)
		if now.Sub(updateTimeVal) > 10*time.Second {
			// 需要刷新 token
			sess.Set("update_time", now)
			sess.Save()
			return
		}
	}
}

func CheckLogin() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 有些东西不需要登录校验，第二种写法
		if ctx.Request.URL.Path == "/users/login" ||
			ctx.Request.URL.Path == "/users/register" {
			return
		}
		sess := sessions.Default(ctx)
		id := sess.Get("userId")
		if id == nil {
			ctx.AbortWithStatus(http.StatusUnauthorized)
			return
		}
	}
}
