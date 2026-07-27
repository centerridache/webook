package main

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/pkg/grpcx"
	"github.com/webook-project/webook/webook/pkg/otelx"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

func main() {
	initViperV2Watch()
	shutdown := otelx.Init("follow")
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
		defer cancel()
		shutdown(ctx)
	}()
	app := Init()
	err := app.server.Serve()
	if err != nil {
		panic(err)
	}
}

func initViperV2Watch() {
	cfile := pflag.String("config",
		"config/config.yaml", "配置文件路径")
	pflag.Parse()
	// 直接指定文件路径
	viper.SetConfigFile(*cfile)
	viper.WatchConfig()
	err := viper.ReadInConfig()
	if err != nil {
		panic(err)
	}
}

type App struct {
	server *grpcx.Server
}
