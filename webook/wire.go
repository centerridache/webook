//go:build wireinject

package main

import (
	"github.com/google/wire"
	repository2 "github.com/webook-project/webook/webook/interactive/repository"
	cache2 "github.com/webook-project/webook/webook/interactive/repository/cache"
	dao2 "github.com/webook-project/webook/webook/interactive/repository/dao"
	service2 "github.com/webook-project/webook/webook/interactive/service"
	article3 "github.com/webook-project/webook/webook/internal/events/article"
	feedevt "github.com/webook-project/webook/webook/internal/events/feed"
	userevt "github.com/webook-project/webook/webook/internal/events/user"
	"github.com/webook-project/webook/webook/internal/repository"
	article2 "github.com/webook-project/webook/webook/internal/repository/article"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/dao"
	"github.com/webook-project/webook/webook/internal/repository/dao/article"
	"github.com/webook-project/webook/webook/internal/service"
	"github.com/webook-project/webook/webook/internal/web"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/ioc"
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
		ioc.InitDb,
		ioc.InitRedis,
		ioc.InitRLockClient,
		ioc.InitLogger,
		ioc.InitKafka,
		ioc.NewConsumers,
		ioc.NewSyncProducer,

		rankingServiceSet,
		ioc.InitEtcd,
		ioc.InitIntrGRPCClientV1,
		ioc.InitFollowGRPCClient,
		ioc.InitCommentGRPCClient,
		ioc.InitSearchGRPCClient,
		ioc.InitRewardGRPCClient,
		ioc.InitFeedGRPCClient,
		ioc.InitTagGRPCClient,

		ioc.InitJobs,
		ioc.InitRankingJob,
		ioc.InitArticleWithdrawCleanupJob,
		ioc.InitAINewsDigestJob,

		article3.NewKafkaProducer,
		feedevt.NewKafkaFeedProducerWithUnread,
		userevt.NewSaramaSyncProducer,
		wire.Bind(new(userevt.Producer), new(*userevt.SaramaSyncProducer)),
		dao.NewGORMUserDAO,
		article.NewGORMArticleDAO,

		cache.NewRedisUserCache,
		cache.NewRedisCodeCache,
		cache.NewRedisArticleCache,
		cache.NewRedisRecommendSeenStore,
		cache.NewRedisNoticeUnreadStore,

		repository.NewCachedUserRepository,
		repository.NewCachedCodeRepository,
		article2.NewArticleRepository,

		ioc.InitSmsAuthService,
		ioc.InitSMSService,
		ioc.InitRegistrationMailer,
		ioc.InitWechatService,
		ioc.InitUserService,
		service.NewCodeService,
		service.NewArticleService,

		ijwt.NewRedisJWTHandler,
		web.NewUserHandler,
		ioc.InitArticleHandler,
		ioc.InitCommentHandler,
		web.NewSearchHandler,
		web.NewAiNewsDigestHandler,
		ioc.InitFeedHandler,
		web.NewAuthorTagHandler,
		web.NewRewardHandler,
		web.NewOAuth2WechatHandler,

		ioc.InitWebServer,
		ioc.InitMiddlewares,
		wire.Struct(new(App), "*"),
	)
	return new(App)
}
