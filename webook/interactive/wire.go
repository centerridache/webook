//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/interactive/events"
	"github.com/webook-project/webook/webook/interactive/grpc"
	"github.com/webook-project/webook/webook/interactive/ioc"
	"github.com/webook-project/webook/webook/interactive/repository"
	"github.com/webook-project/webook/webook/interactive/repository/cache"
	"github.com/webook-project/webook/webook/interactive/repository/dao"
	"github.com/webook-project/webook/webook/interactive/service"
	"github.com/google/wire"
)

var thirdPartySet = wire.NewSet(
	ioc.InitDST,
	ioc.InitSRC,
	ioc.InitBizDB,
	ioc.InitLogger,
	ioc.InitKafka,
	ioc.InitDoubleWritePool,
	// 暂时不理会 consumer 怎么启动
	ioc.InitSyncProducer,
	ioc.InitRedis)

var interactiveSvcProvider = wire.NewSet(
	service.NewInteractiveService,
	repository.NewCachedInteractiveRepository,
	dao.NewGORMInteractiveDAO,
	cache.NewRedisInteractiveCache,
)

var migratorProvider = wire.NewSet(
	ioc.InitMigradatorProducer,
	ioc.InitMigratorWeb,
	ioc.InitFixDataConsumer,
)

func InitAPP() *App {
	wire.Build(interactiveSvcProvider,
		thirdPartySet,
		events.NewInteractiveReadEventBatchConsumer,
		grpc.NewInteractiveServiceServer,
		ioc.NewConsumers,
		migratorProvider,
		ioc.InitGRPCxServer,
		wire.Struct(new(App), "*"),
	)
	return new(App)
}
