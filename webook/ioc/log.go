package ioc

import (
	"os"
	"strings"

	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/zap"
)

func InitLogger() logger.LoggerV1 {
	var (
		l   *zap.Logger
		err error
	)
	if strings.EqualFold(strings.TrimSpace(viper.GetString("app.env")), "prod") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("WEBOOK_ENV")), "prod") {
		l, err = zap.NewProduction()
	} else {
		l, err = zap.NewDevelopment()
	}
	if err != nil {
		panic(err)
	}
	return logger.NewZapLogger(l)
}
