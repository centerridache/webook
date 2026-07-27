package ioc

import (
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/webook-project/webook/webook/internal/web"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/internal/web/middleware"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/ginx/middlewares/metric"
	logger2 "github.com/webook-project/webook/webook/pkg/logger"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

func InitWebServer(mdls []gin.HandlerFunc, userHdl *web.UserHandler,
	oauth2WechatHandler *web.OAuth2WechatHandler, articleHdl *web.ArticleHandler,
	commentHdl *web.CommentHandler, searchHdl *web.SearchHandler,
	aiNewsHdl *web.AiNewsDigestHandler) *gin.Engine {
	server := gin.Default()
	server.Use(mdls...)
	userHdl.RegisterRoutes(server)
	articleHdl.RegisterRoutes(server)
	if commentHdl != nil {
		commentHdl.RegisterRoutes(server)
	}
	if searchHdl != nil {
		searchHdl.RegisterRoutes(server)
	}
	if aiNewsHdl != nil {
		aiNewsHdl.RegisterRoutes(server)
	}
	oauth2WechatHandler.RegisterRoutes(server)
	(&web.ObservabilityHandler{}).RegisterRoutes(server)
	return server
}

func InitMiddlewares(redisClient redis.Cmdable,
	l logger2.LoggerV1,
	jwtHdl ijwt.Handler) []gin.HandlerFunc {
	ginx.L = l
	//bd := logger.NewBuilder(func(ctx context.Context, al *logger.AccessLog) {
	//	l.Debug("访问日志", logger2.Field{Key: "al", Value: al})
	//}).AllowReqBody(true).AllowRespBody()
	//viper.OnConfigChange(func(e fsnotify.Event) {
	//	ok := viper.GetBool("web.logreq")
	//	bd.AllowReqBody(ok)
	//
	//})
	ginx.InitCounter(prometheus.CounterOpts{
		Namespace: "mygo",
		Subsystem: "webook",
		Name:      "http_biz_code",
		Help:      "HTTP 业务错误码",
	})
	return []gin.HandlerFunc{
		corsHdl(),
		(&metric.MiddlewareBuilder{
			Namespace:  "mygo",
			Subsystem:  "webook",
			Name:       "gin_http",
			Help:       "统计 GIN 的 HTTP 接口",
			InstanceID: "my-instance-1",
		}).Build(),
		//bd.Build(),
		otelgin.Middleware("webook"),
		middleware.NewLoginJWTMiddlewareBuilder(jwtHdl).
			IgnorePaths("/users/signup").
			IgnorePaths("/users/register/code/send").
			IgnorePaths("/users/register/code/verify").
			IgnorePaths("/users/register/complete").
			IgnorePaths("/users/refresh_token").
			IgnorePaths("/users/login_sms/code/send").
			IgnorePaths("/users/login_sms").
			IgnorePaths("/users/login_email/code/send").
			IgnorePaths("/users/login_email").
			IgnorePaths("/oauth2/wechat/authurl").
			IgnorePaths("/users/login").
			IgnorePaths("/oauth2/wechat/callback").
			IgnorePaths("/test/metric").
			IgnorePaths("/hello").
			IgnorePaths("/digest/ai-news").
			Build(),
		//ratelimit.NewBuilder(redisClient, time.Second, 100).Build(),
	}
}

func corsHdl() gin.HandlerFunc {
	// 与前端实际地址一致（含协议、主机、端口），否则浏览器 OPTIONS 预检会得到 403。
	// gin-contrib/cors：AllowOrigins 中含且仅含一个 * 时须 AllowWildcard=true，例如 http://1.2.3.4:* 表示该 IP 任意端口。
	origins := viper.GetStringSlice("web.cors_allow_origins")
	if len(origins) == 0 {
		origins = []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	}
	allowWildcard := viper.GetBool("web.cors_allow_wildcard")
	if !allowWildcard {
		for _, o := range origins {
			if strings.Contains(strings.TrimSpace(o), "*") {
				allowWildcard = true
				break
			}
		}
	}
	return cors.New(cors.Config{
		AllowOrigins:  origins,
		AllowWildcard: allowWildcard,
		// gin 对 http://host:* 的通配只匹配带 ":端口" 的 Origin；前端在 80 时 Origin 为 http://host（无端口），需补一层判断
		AllowOriginFunc: corsAllowOriginFuncImplicitPort(origins),

		// 2. 允许的方法
		AllowMethods: []string{"POST", "GET", "OPTIONS", "PUT", "DELETE"},

		// 3. 允许的头部：补充 Authorization 用于鉴权
		AllowHeaders: []string{"Content-Type", "AccessToken", "X-CSRF-Token", "Authorization", "Token"},

		// 4. 暴露的头部：让前端 axios 能读到这两个 token
		ExposeHeaders: []string{"x-jwt-token", "x-refresh-token"},

		// 5. 允许携带凭证(cookie等)（对应前端的 withCredentials: true）
		AllowCredentials: true,

		// 预检请求的缓存时间
		MaxAge: 12 * time.Hour,
	})
}

// corsAllowOriginFuncImplicitPort 在 gin-contrib/cors 内置校验之后调用：
// - 「http(s)://host:*」同时允许无端口 Origin（默认 80/443 时浏览器常省略端口）；
// - 配置里写死的「http(s)://host:80」或「:443」也与无端口 Origin 等价。
func corsAllowOriginFuncImplicitPort(origins []string) func(origin string) bool {
	return func(origin string) bool {
		o := strings.ToLower(strings.TrimSpace(origin))
		for _, allowed := range origins {
			a := strings.ToLower(strings.TrimSpace(allowed))
			if strings.HasSuffix(a, ":*") {
				base := strings.TrimSuffix(a, ":*")
				if base != "" && (o == base || strings.HasPrefix(o, base+":")) {
					return true
				}
				continue
			}
			if strings.HasSuffix(a, ":80") && strings.TrimSuffix(a, ":80") == o {
				return true
			}
			if strings.HasSuffix(a, ":443") && strings.TrimSuffix(a, ":443") == o {
				return true
			}
		}
		return false
	}
}
