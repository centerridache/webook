//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/feed/events"
	"github.com/webook-project/webook/webook/feed/grpc"
	"github.com/webook-project/webook/webook/feed/ioc"
	"github.com/webook-project/webook/webook/feed/repository"
	"github.com/webook-project/webook/webook/feed/repository/cache"
	"github.com/webook-project/webook/webook/feed/repository/dao"
	"github.com/webook-project/webook/webook/feed/service"
	"github.com/google/wire"
)

var serviceProviderSet = wire.NewSet(
	dao.NewFeedPushEventDAO,
	dao.NewFeedPullEventDAO,
	cache.NewFeedEventCache,
	repository.NewFeedEventRepo,
)

var thirdProvider = wire.NewSet(
	ioc.InitEtcdClient,
	ioc.InitLogger,
	ioc.InitRedis,
	ioc.InitKafka,
	ioc.InitDB,
	ioc.InitFollowClient,
)

func Init() *App {
	wire.Build(
		thirdProvider,
		serviceProviderSet,
		ioc.RegisterHandler,
		service.NewFeedService,
		grpc.NewFeedEventGrpcSvc,
		events.NewArticleEventConsumer,
		events.NewFeedEventConsumer,
		ioc.InitGRPCxServer,
		ioc.NewConsumers,
		wire.Struct(new(App), "*"),
	)
	return new(App)
}
