//go:build wireinject

package main

import (
	"github.com/webook-project/webook/webook/payment/grpc"
	"github.com/webook-project/webook/webook/payment/ioc"
	"github.com/webook-project/webook/webook/payment/repository"
	"github.com/webook-project/webook/webook/payment/repository/dao"
	"github.com/webook-project/webook/webook/payment/web"
	"github.com/webook-project/webook/webook/pkg/wego"
	"github.com/google/wire"
)

func InitApp() *wego.App {
	wire.Build(
		ioc.InitEtcdClient,
		ioc.InitKafka,
		ioc.InitProducer,
		ioc.InitWechatClient,
		dao.NewPaymentGORMDAO,
		ioc.InitDB,
		repository.NewPaymentRepository,
		grpc.NewWechatServiceServer,
		ioc.InitWechatNativeService,
		ioc.InitWechatConfig,
		ioc.InitWechatNotifyHandler,
		ioc.InitGRPCServer,
		web.NewWechatHandler,
		ioc.InitGinServer,
		ioc.InitLogger,
		ioc.InitSyncWechatOrderJob,
		ioc.InitJobs,
		wire.Struct(new(wego.App), "WebServer", "GRPCServer", "Cron"))
	return new(wego.App)
}
