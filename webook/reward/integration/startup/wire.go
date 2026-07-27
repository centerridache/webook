//go:build wireinject

package startup

import (
	pmtv1 "github.com/webook-project/webook/webook/api/proto/gen/payment/v1"
	"github.com/webook-project/webook/webook/reward/repository"
	"github.com/webook-project/webook/webook/reward/repository/cache"
	"github.com/webook-project/webook/webook/reward/repository/dao"
	"github.com/webook-project/webook/webook/reward/service"
	"github.com/google/wire"
)

var thirdPartySet = wire.NewSet(InitTestDB, InitLogger, InitRedis)

// TODO 解决wire注入问题
func InitWechatNativeSvc(client pmtv1.WechatPaymentServiceClient) *service.WechatNativeRewardService {
	wire.Build(service.NewWechatNativeRewardService,
		thirdPartySet,
		cache.NewRewardRedisCache,
		repository.NewRewardRepository, dao.NewRewardGORMDAO)
	return new(service.WechatNativeRewardService)
}
