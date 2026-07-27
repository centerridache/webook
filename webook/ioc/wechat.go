package ioc

import (
	"os"

	"github.com/webook-project/webook/webook/internal/service/oauth2/wechat"
	logger2 "github.com/webook-project/webook/webook/pkg/logger"
)

//	func InitWechatService() wechat.Service {
//		appId, ok := os.LookupEnv("WECHAT_APP_ID")
//		if !ok {
//			panic("未配置 WECHAT_APP_ID")
//		}
//		appKey, ok := os.LookupEnv("WECHAT_APP_SECRET")
//		if !ok {
//			panic("未配置 WECHAT_APP_SECRET")
//		}
//		return wechat.NewService(appId, appKey)
//	}
func InitWechatService(l logger2.LoggerV1) wechat.Service {
	appId, ok := os.LookupEnv("WECHAT_APP_ID")
	if !ok {
		// 测试时使用默认值
		appId = "test_app_id"
	}
	appKey, ok := os.LookupEnv("WECHAT_APP_SECRET")
	if !ok {
		// 测试时使用默认值
		appKey = "test_app_secret"
	}
	return wechat.NewService(appId, appKey, l)
}

//func NewWechatHandlerConfig() web.WechatHandlerConfig {
//	return web.WechatHandlerConfig{
//		Secure: false,
//	}
//}
