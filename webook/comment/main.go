package main

import (
	"context"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/grpcx"
	"github.com/webook-project/webook/webook/pkg/otelx"
)

func main() {
	initViperV2Watch()
	shutdown := otelx.Init("comment")
	defer shutdown(context.Background())

	app := Init()
	if err := app.server.Serve(); err != nil {
		panic(err)
	}
}

func initViperV2Watch() {
	cfile := pflag.String("config", "config/dev.yaml", "配置文件路径")
	pflag.Parse()
	viper.SetConfigFile(*cfile)
	viper.WatchConfig()
	if err := viper.ReadInConfig(); err != nil {
		panic(err)
	}
}

type App struct {
	server *grpcx.Server
}
