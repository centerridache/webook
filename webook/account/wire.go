//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/account/grpc"
	"github.com/webook-project/webook/webook/account/ioc"
	"github.com/webook-project/webook/webook/account/repository"
	"github.com/webook-project/webook/webook/account/repository/dao"
	"github.com/webook-project/webook/webook/account/service"
	"github.com/webook-project/webook/webook/pkg/wego"
	"github.com/google/wire"
)

func Init() *wego.App {
	wire.Build(
		ioc.InitDB,
		ioc.InitLogger,
		ioc.InitEtcdClient,
		ioc.InitGRPCxServer,
		dao.NewCreditGORMDAO,
		repository.NewAccountRepository,
		service.NewAccountService,
		grpc.NewAccountServiceServer,
		wire.Struct(new(wego.App), "GRPCServer"))
	return new(wego.App)
}
