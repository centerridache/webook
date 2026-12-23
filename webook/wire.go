//go:build wireinject

package main

import (
	repository2 "github.com/webook-project/webook/webook/interactive/repository"
	cache2 "github.com/webook-project/webook/webook/interactive/repository/cache"
	dao2 "github.com/webook-project/webook/webook/interactive/repository/dao"
	service2 "github.com/webook-project/webook/webook/interactive/service"
	article3 "github.com/webook-project/webook/webook/internal/events/article"
	feedevt "github.com/webook-project/webook/webook/internal/events/feed"
	"github.com/webook-project/webook/webook/internal/repository"
	article2 "github.com/webook-project/webook/webook/internal/repository/article"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/dao"
	"github.com/webook-project/webook/webook/internal/repository/dao/article"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/internal/web"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/ioc"
	"github.com/google/wire"
)

var rankingServiceSet = wire.NewSet(
	repository.NewCachedRankingRepository,
	cache.NewRedisRankingCache,
	cache.NewRankingLocalCache,
	service.NewBatchRankingService,
)

var interactiveSvcProvider = wire.NewSet(
	service2.NewInteractiveService,
	repository2.NewCachedInteractiveRepository,
	dao2.NewGORMInteractiveDAO,
	cache2.NewRedisInteractiveCache,
)

func InitWebServer() *App {
	wire.Build(
		// 最基础的第三方
		ioc.InitDb,
		ioc.InitRedis,
		ioc.InitRLockClient,
		ioc.InitLogger,
		ioc.InitKafka,
		ioc.NewConsumers,
		ioc.NewSyncProducer,

		//interactiveSvcProvider,
		// 流量控制用
		//ioc.InitIntrGRPCClient,
		rankingServiceSet,
		// etcd
		ioc.InitEtcd,
		ioc.InitIntrGRPCClientV1,
		ioc.InitFollowGRPCClient,
		ioc.InitCommentGRPCClient,
		ioc.InitSearchGRPCClient,
		ioc.InitRewardGRPCClient,
		ioc.InitFeedGRPCClient,

		ioc.InitJobs,
		ioc.InitRankingJob,
		ioc.InitArticleWithdrawCleanupJob,
		ioc.InitAINewsDigestJob,

		// consumer
		article3.NewKafkaProducer,
		feedevt.NewKafkaFeedProducer,
		// 初始化Dao
		dao.NewGORMUserDAO,
		article.NewGORMArticleDAO,

		// cache
		cache.NewRedisUserCache,
		cache.NewRedisCodeCache,
		cache.NewRedisArticleCache,

		// 初始化Repository
		repository.NewCachedUserRepository,
		repository.NewCachedCodeRepository,
		article2.NewArticleRepository,

		// 初始化Service
		ioc.InitSmsAuthService,
		ioc.InitSMSService,
		ioc.InitRegistrationMailer,
		ioc.InitWechatService,
		service.NewUserService,
		service.NewCodeService,
		service.NewArticleService,

		ijwt.NewRedisJWTHandler,
		web.NewUserHandler,
		web.NewArticleHandler,
		web.NewCommentHandler,
		web.NewSearchHandler,
		web.NewAiNewsDigestHandler,
		web.NewFeedHandler,
		web.NewOAuth2WechatHandler,

		//ioc.NewWechatHandlerConfig,
		ioc.InitWebServer,
		ioc.InitMiddlewares,
		wire.Struct(new(App), "*"),
	)
	return new(App)
}
