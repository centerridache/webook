package ioc

import (
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	feedevt "github.com/webook-project/webook/webook/internal/events/feed"
	userevt "github.com/webook-project/webook/webook/internal/events/user"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/internal/web"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/internal/web/middleware"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/ginx/middlewares/metric"
	ginlimit "github.com/webook-project/webook/webook/pkg/ginx/middlewares/ratelimit"
	logger2 "github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/ratelimit"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

func InitArticleHandler(
	svc service.ArticleService,
	intrSvc intrv1.InteractiveServiceClient,
	l logger2.LoggerV1,
	rankingRepo repository.RankingRepository,
	followSvc followv1.FollowServiceClient,
	rewardSvc rewardv1.RewardServiceClient,
	feedProducer feedevt.Producer,
	seenStore cache.RecommendSeenStore,
) *web.ArticleHandler {
	h := web.NewArticleHandler(svc, intrSvc, l, rankingRepo, followSvc, rewardSvc)
	h.SetFeedProducer(feedProducer)
	h.SetSeenStore(seenStore)
	return h
}

func InitCommentHandler(
	client commentv1.CommentServiceClient,
	userSvc service.UserService,
	artSvc service.ArticleService,
	feedProducer feedevt.Producer,
) *web.CommentHandler {
	h := web.NewCommentHandler(client, userSvc)
	h.SetNotificationDeps(artSvc, feedProducer)
	return h
}

func InitFeedHandler(
	feedClient feedv1.FeedSvcClient,
	followSvc followv1.FollowServiceClient,
	artSvc service.ArticleService,
	userSvc service.UserService,
	intrSvc intrv1.InteractiveServiceClient,
	l logger2.LoggerV1,
	unreadStore cache.NoticeUnreadStore,
) *web.FeedHandler {
	h := web.NewFeedHandler(feedClient, followSvc, artSvc, userSvc, intrSvc, l)
	h.SetUnreadStore(unreadStore)
	return h
}

func InitUserService(
	repo repository.UserRepository,
	l logger2.LoggerV1,
	producer userevt.Producer,
) service.UserService {
	svc := service.NewUserService(repo, l)
	if s, ok := svc.(*service.UserServiceStruct); ok && producer != nil {
		s.SetSearchSyncProducer(producer)
	}
	return svc
}

func InitWebServer(
	mdls []gin.HandlerFunc,
	userHdl *web.UserHandler,
	oauth2WechatHandler *web.OAuth2WechatHandler,
	articleHdl *web.ArticleHandler,
	commentHdl *web.CommentHandler,
	searchHdl *web.SearchHandler,
	aiNewsHdl *web.AiNewsDigestHandler,
	feedHdl *web.FeedHandler,
	authorTagHdl *web.AuthorTagHandler,
	rewardHdl *web.RewardHandler,
) *gin.Engine {
	if strings.EqualFold(strings.TrimSpace(viper.GetString("app.env")), "prod") {
		gin.SetMode(gin.ReleaseMode)
	}
	server := gin.Default()
	trustedProxies := viper.GetStringSlice("web.trusted_proxies")
	if len(trustedProxies) == 0 {
		trustedProxies = nil
	}
	if err := server.SetTrustedProxies(trustedProxies); err != nil {
		panic(err)
	}
	server.Use(mdls...)
	server.Static("/uploads", web.ResolveUploadDir())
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
	if feedHdl != nil {
		feedHdl.RegisterRoutes(server)
	}
	if authorTagHdl != nil {
		authorTagHdl.RegisterRoutes(server)
	}
	if rewardHdl != nil {
		rewardHdl.RegisterRoutes(server)
	}
	oauth2WechatHandler.RegisterRoutes(server)
	if viper.GetBool("web.enable_debug_routes") {
		(&web.ObservabilityHandler{}).RegisterRoutes(server)
	}
	return server
}

func InitMiddlewares(
	redisClient redis.Cmdable,
	l logger2.LoggerV1,
	jwtHdl ijwt.Handler,
) []gin.HandlerFunc {
	ginx.L = l
	ginx.InitCounter(prometheus.CounterOpts{
		Namespace: "mygo",
		Subsystem: "webook",
		Name:      "http_biz_code",
		Help:      "HTTP 业务错误码",
	})

	mdls := []gin.HandlerFunc{
		corsHdl(),
		(&metric.MiddlewareBuilder{
			Namespace:  "mygo",
			Subsystem:  "webook",
			Name:       "gin_http",
			Help:       "统计 GIN 的 HTTP 接口",
			InstanceID: resolveInstanceID(),
		}).Build(),
		otelgin.Middleware("webook"),
	}

	viper.SetDefault("web.ratelimit.enable", true)
	if redisClient != nil && viper.GetBool("web.ratelimit.enable") {
		globalRPS := viper.GetInt("web.ratelimit.global_rps")
		if globalRPS <= 0 {
			globalRPS = 300
		}
		codePerMin := viper.GetInt("web.ratelimit.code_per_minute")
		if codePerMin <= 0 {
			codePerMin = 5
		}
		publishPerMin := viper.GetInt("web.ratelimit.publish_per_minute")
		if publishPerMin <= 0 {
			publishPerMin = 15
		}

		globalLimiter := ratelimit.NewRedisSlideWindowLimiter(redisClient, time.Second, globalRPS)
		codeLimiter := ratelimit.NewRedisSlideWindowLimiter(redisClient, time.Minute, codePerMin)
		publishLimiter := ratelimit.NewRedisSlideWindowLimiter(redisClient, time.Minute, publishPerMin)

		mdls = append(mdls,
			ginlimit.NewBuilder(globalLimiter).Prefix("rl:ip:global").Build(),
			ginlimit.NewBuilder(codeLimiter).Prefix("rl:ip:code").OnlyPaths(
				"/users/register/code/send",
				"/users/login_sms/code/send",
				"/users/login_email/code/send",
			).Build(),
			ginlimit.NewBuilder(publishLimiter).Prefix("rl:ip:publish").OnlyPaths(
				"/articles/publish",
			).Build(),
		)
	}

	jwtBuilder := middleware.NewLoginJWTMiddlewareBuilder(jwtHdl).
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
		IgnorePaths("/hello").
		IgnorePaths("/digest/ai-news").
		IgnorePaths("/authors/profile").
		IgnorePaths("/authors/articles").
		IgnorePaths("/tags/biz").
		IgnorePaths("/articles/recommend").
		IgnorePaths("/comments/list").
		IgnorePaths("/comments/replies").
		IgnorePaths("/search").
		IgnoreGETPrefix("/articles/pub/").
		IgnoreGETPrefix("/uploads/")
	if viper.GetBool("web.enable_debug_routes") {
		jwtBuilder.IgnorePaths("/test/metric")
	}
	mdls = append(mdls, jwtBuilder.Build())
	return mdls
}

func resolveInstanceID() string {
	if pod := strings.TrimSpace(os.Getenv("POD_NAME")); pod != "" {
		return pod
	}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return "webook-gateway"
}

func corsHdl() gin.HandlerFunc {
	origins := viper.GetStringSlice("web.cors_allow_origins")
	if len(origins) == 0 {
		origins = []string{"http://localhost:3000", "http://127.0.0.1:3000", "http://localhost:3100", "http://127.0.0.1:3100"}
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
		AllowOrigins:     origins,
		AllowWildcard:    allowWildcard,
		AllowOriginFunc:  corsAllowOriginFuncImplicitPort(origins),
		AllowMethods:     []string{"POST", "GET", "OPTIONS", "PUT", "DELETE"},
		AllowHeaders:     []string{"Content-Type", "AccessToken", "X-CSRF-Token", "Authorization", "Token", "X-Visitor-Id"},
		ExposeHeaders:    []string{"x-jwt-token", "x-refresh-token"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}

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
