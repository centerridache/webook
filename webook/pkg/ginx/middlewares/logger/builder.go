package logger

import (
	"bytes"
	"context"
	"io"
	"time"

	"go.uber.org/atomic"

	"github.com/gin-gonic/gin"
)

// 注意点：
// 1. 小心日志内容过多，URL 可能很长，请求体，响应体可能很大，要考虑是否完整打印
// 2. 考虑 1 的问题，以及用户可能换用不同的日志框架，所以要有足够的灵活性
// 3. 考虑动态开关，结合监听配置文件，小心并发安全
type MiddlewareBuilder struct {
	allowReqBody  *atomic.Bool
	allowRespBody bool
	loggerFunc    func(ctx context.Context, al *AccessLog)
}

func NewBuilder(fn func(ctx context.Context, al *AccessLog)) *MiddlewareBuilder {
	return &MiddlewareBuilder{
		loggerFunc:   fn,
		allowReqBody: atomic.NewBool(false),
	}
}

func (b *MiddlewareBuilder) AllowReqBody(ok bool) *MiddlewareBuilder {
	b.allowReqBody.Store(ok)
	return b
}

func (b *MiddlewareBuilder) AllowRespBody() *MiddlewareBuilder {

	b.allowRespBody = true
	return b
}

func (b *MiddlewareBuilder) Build() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 借助 http header 来传递超市信息
		//timeout := ctx.GetHeader("x-timeout").(int64)
		//t := time.UnixMilli(timeout)
		//reqCtx,cancel := context.WithDeadline(ctx, t)
		//defer cancel()
		start := time.Now()
		url := ctx.Request.URL.String()
		if len(url) > 1024 {
			url = url[:1024]
		}
		al := &AccessLog{
			Method: ctx.Request.Method,
			// URL 本身可能很长
			Url: url,
		}
		if b.allowReqBody.Load() && ctx.Request.Body != nil {
			// body 用完就没了
			body, _ := io.ReadAll(ctx.Request.Body)
			reader := io.NopCloser(bytes.NewReader(body))
			ctx.Request.Body = reader

			//ctx.Request.GetBody = func() (io.ReadCloser, error) {
			//	return reader, nil
			//}
			if len(body) > 1024 {
				body = body[:1024]
			}
			// 消耗CPU以及内存，会产生复制
			al.ReqBody = string(body)
		}
		if b.allowRespBody {
			ctx.Writer = responseWriter{
				al:             al,
				ResponseWriter: ctx.Writer,
			}
		}
		defer func() {
			al.Duration = time.Since(start).String()
			b.loggerFunc(ctx, al)
		}()

		// 执行到业务逻辑
		ctx.Next()
		//b.loggerFunc(ctx, al)
	}
}

type responseWriter struct {
	al *AccessLog
	gin.ResponseWriter
}

func (w responseWriter) WriteHeader(statusCode int) {
	w.al.Status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w responseWriter) Write(data []byte) (int, error) {
	w.al.RespBody = string(data)
	return w.ResponseWriter.Write(data)
}

func (w responseWriter) WriteString(data string) (int, error) {
	w.al.RespBody = data[:1024]
	return w.ResponseWriter.WriteString(data)
}

type AccessLog struct {
	// http 请求方法
	Method string
	// 请求路径
	Url      string
	Duration string
	ReqBody  string
	RespBody string
	Status   int
}
