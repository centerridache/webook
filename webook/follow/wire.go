//go:build wireinject

package main

import (
	grpc2 "github.com/webook-project/webook/webook/follow/grpc"
	"github.com/webook-project/webook/webook/follow/ioc"
	"github.com/webook-project/webook/webook/follow/repository"
	"github.com/webook-project/webook/webook/follow/repository/cache"
	"github.com/webook-project/webook/webook/follow/repository/dao"
	"github.com/webook-project/webook/webook/follow/service"
	ioc2 "github.com/webook-project/webook/webook/reward/ioc"
	"github.com/google/wire"
)

var serviceProviderSet = wire.NewSet(
	dao.NewGORMFollowRelationDAO,
	repository.NewFollowRelationRepository,
	cache.NewRedisFollowCache,
	service.NewFollowRelationService,
	grpc2.NewFollowRelationServiceServer,
)

var thirdProvider = wire.NewSet(
	ioc.InitDB,
	ioc.InitLogger,
	ioc2.InitRedis,
)

func Init() *App {
	wire.Build(
		thirdProvider,
		serviceProviderSet,
		ioc.InitGRPCxServer,
		wire.Struct(new(App), "*"),
	)
	return new(App)
}
