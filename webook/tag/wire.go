//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/pkg/wego"
	"github.com/webook-project/webook/webook/tag/grpc"
	"github.com/webook-project/webook/webook/tag/ioc"
	"github.com/webook-project/webook/webook/tag/repository/cache"
	"github.com/webook-project/webook/webook/tag/repository/dao"
	"github.com/webook-project/webook/webook/tag/service"
	"github.com/google/wire"
)

var thirdProvider = wire.NewSet(
	ioc.InitRedis,
	ioc.InitLogger,
	ioc.InitDB,
	ioc.InitEtcdClient,
)

func Init() *wego.App {
	wire.Build(
		thirdProvider,
		cache.NewRedisTagCache,
		dao.NewGORMTagDAO,
		ioc.InitRepository,
		ioc.InitGRPCxServer,
		service.NewTagService,
		grpc.NewTagServiceServer,
		wire.Struct(new(wego.App), "GRPCServer"),
	)
	return new(wego.App)
}
