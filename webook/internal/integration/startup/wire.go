//go:build wireinject

package startup

import (
	article3 "github.com/webook-project/webook/webook/internal/events/article"
	"github.com/webook-project/webook/webook/internal/repository"
	article2 "github.com/webook-project/webook/webook/internal/repository/article"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/dao"
	"github.com/webook-project/webook/webook/internal/repository/dao/article"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/internal/web"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/ioc"
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
)

var thirdProvider = wire.NewSet(
	InitRedis, InitTestDB, InitLog,
	ioc.NewSyncProducer,
	InitKafka,
)
var userSvcProvider = wire.NewSet(
	dao.NewGORMUserDAO,
	cache.NewRedisUserCache,
	repository.NewCachedUserRepository,
	service.NewUserService)

var articlSvcProvider = wire.NewSet(
	article.NewGORMArticleDAO,
	cache.NewRedisArticleCache,
	article2.NewArticleRepository,
	service.NewArticleService)

func InitWebServer() *gin.Engine {
	wire.Build(
		thirdProvider,
		userSvcProvider,
		articlSvcProvider,
		article3.NewKafkaProducer,
		cache.NewRedisCodeCache,
		repository.NewCachedCodeRepository,
		// service 部分
		ioc.InitSmsAuthService,
		ioc.InitSMSService,
		ioc.InitRegistrationMailer,

		// 指定啥也不干的 wechat service
		InitPhantomWechatService,
		service.NewCodeService,
		// handler 部分
		web.NewUserHandler,
		web.NewOAuth2WechatHandler,
		web.NewArticleHandler,
		web.NewCommentHandler,
		web.NewSearchHandler,
		web.NewAiNewsDigestHandler,
		initWechatHandler,
		ijwt.NewRedisJWTHandler,

		// gin 的中间件
		ioc.InitMiddlewares,

		// Web 服务器
		ioc.InitWebServer,
		ioc.InitEtcd,
		ioc.InitIntrGRPCClientV1,
	)
	// 随便返回一个
	return gin.Default()
}

func InitArticleHandler(dao article.ArticleDAO) *web.ArticleHandler {
	wire.Build(thirdProvider,
		userSvcProvider,
		article3.NewKafkaProducer,
		cache.NewRedisArticleCache,
		service.NewArticleService,
		web.NewArticleHandler,
		article2.NewArticleRepository,
		ioc.InitEtcd,
		ioc.InitIntrGRPCClientV1,
	)
	return new(web.ArticleHandler)
}

func InitUserSvc() service.UserService {
	wire.Build(thirdProvider, userSvcProvider)
	return service.NewUserService(nil, nil)
}

func InitJwtHdl() ijwt.Handler {
	wire.Build(thirdProvider, ijwt.NewRedisJWTHandler)
	return ijwt.NewRedisJWTHandler(nil)
}
