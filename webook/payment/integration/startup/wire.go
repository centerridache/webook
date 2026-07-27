//go:build wireinject

package startup

import (
	"github.com/webook-project/webook/webook/payment/ioc"
	"github.com/webook-project/webook/webook/payment/repository"
	"github.com/webook-project/webook/webook/payment/repository/dao"
	"github.com/webook-project/webook/webook/payment/service/wechat"
	"github.com/google/wire"
)

var thirdPartySet = wire.NewSet(ioc.InitLogger, InitTestDB)

var wechatNativeSvcSet = wire.NewSet(
	ioc.InitWechatClient,
	dao.NewPaymentGORMDAO,
	repository.NewPaymentRepository,
	ioc.InitWechatNativeService,
	ioc.InitWechatConfig)

func InitWechatNativeService() *wechat.NativePaymentService {
	wire.Build(wechatNativeSvcSet, thirdPartySet)
	return new(wechat.NativePaymentService)
}
