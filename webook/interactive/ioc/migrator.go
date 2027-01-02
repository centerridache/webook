package ioc

import (
	"os"

	"github.com/IBM/sarama"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/interactive/repository/dao"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/gormx/connpool"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/migrator/events"
	"github.com/webook-project/webook/webook/pkg/migrator/events/fixer"
	"github.com/webook-project/webook/webook/pkg/migrator/scheduler"
)

const topic = "migrator_interactives"

func InitFixDataConsumer(l logger.LoggerV1,
	src SrcDB,
	dst DstDB,
	client sarama.Client) *fixer.Consumer[dao.Interactive] {
	res, err := fixer.NewConsumer[dao.Interactive](client, l,
		topic, src, dst)
	if err != nil {
		panic(err)
	}
	return res
}

func InitMigradatorProducer(p sarama.SyncProducer) events.Producer {
	return events.NewSaramaProducer(p, topic)
}

func InitMigratorWeb(
	l logger.LoggerV1,
	src SrcDB,
	dst DstDB,
	pool *connpool.DoubleWritePool,
	producer events.Producer,
) *ginx.Server {
	// 在这里，有多少张表，你就初始化多少个 scheduler
	intrSch := scheduler.NewScheduler[dao.Interactive](l, src, dst, pool, producer)
	engine := gin.Default()
	ginx.InitCounter(prometheus.CounterOpts{
		Namespace: "geekbang_daming",
		Subsystem: "webook_intr_admin",
		Name:      "http_biz_code",
		Help:      "HTTP 的业务错误码",
	})
	token := os.Getenv("MIGRATOR_ADMIN_TOKEN")
	if token == "" {
		token = viper.GetString("migrator.http.token")
	}
	migratorGroup := engine.Group("/migrator", scheduler.BearerAuthMiddleware(token))
	intrSch.RegisterRoutes(migratorGroup)
	addr := viper.GetString("migrator.web.addr")
	if addr == "" {
		addr = "127.0.0.1:8082"
	}
	return &ginx.Server{
		Addr:   addr,
		Engine: engine,
	}
}
