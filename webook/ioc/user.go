package ioc

import (
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/pkg/redisx"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

//
//import (
//	"github.com/webook-project/webook/webook/internal/repository"
//	"github.com/webook-project/webook/webook/internal/service"
//	logger2 "github.com/webook-project/webook/webook/pkg/logger"
//	"go.uber.org/zap"
//)
//
//func InitUserHandler(repo repository.UserRepository, l logger2.LoggerV1) service.UserService {
//	l, err := zap.NewDevelopment()
//	if err != nil {
//		panic(err)
//	}
//	return service.NewUserService(repo, l)
//}

// InitUserHook 配合 prometheusHook 使用

func InitUserHook(client *redis.Client) cache.UserCache {
	client.AddHook(redisx.NewPrometheusHook(
		prometheus.SummaryOpts{
			Namespace: "mygo",
			Subsystem: "webook",
			Name:      "gin_http",
			Help:      "Redis 用户操作",
			ConstLabels: map[string]string{
				"biz": "user",
			},
		},
	))
	panic("不能调用，只是演示使用")
}
