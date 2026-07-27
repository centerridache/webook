//go:build wireinject

package main

import (
	grpc2 "github.com/webook-project/webook/webook/comment/grpc"
	"github.com/webook-project/webook/webook/comment/ioc"
	"github.com/webook-project/webook/webook/comment/repository"
	"github.com/webook-project/webook/webook/comment/repository/dao"
	"github.com/webook-project/webook/webook/comment/service"
	"github.com/google/wire"
)

var serviceProviderSet = wire.NewSet(
	dao.NewCommentDAO,
	repository.NewCommentRepo,
	service.NewCommentSvc,
	grpc2.NewGrpcServer,
)

var thirdProvider = wire.NewSet(
	ioc.InitLogger,
	ioc.InitDB,
	ioc.InitEtcdClient,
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
