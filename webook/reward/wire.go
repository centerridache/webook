//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/pkg/wego"
	"github.com/webook-project/webook/webook/reward/grpc"
	"github.com/webook-project/webook/webook/reward/ioc"
	"github.com/webook-project/webook/webook/reward/repository"
	"github.com/webook-project/webook/webook/reward/repository/cache"
	"github.com/webook-project/webook/webook/reward/repository/dao"
	"github.com/webook-project/webook/webook/reward/service"
	"github.com/google/wire"
)

var thirdPartySet = wire.NewSet(
	ioc.InitDB,
	ioc.InitLogger,
	ioc.InitEtcdClient,
	ioc.InitRedis)

func Init() *wego.App {
	wire.Build(thirdPartySet,
		service.NewWechatNativeRewardService,
		ioc.InitAccountClient,
		ioc.InitGRPCxServer,
		ioc.InitPaymentClient,
		repository.NewRewardRepository,
		cache.NewRewardRedisCache,
		dao.NewRewardGORMDAO,
		grpc.NewRewardServiceServer,
		wire.Struct(new(wego.App), "GRPCServer"),
	)
	return new(wego.App)
}
