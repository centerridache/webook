package main

import (
	"context"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/feed/events"
	"github.com/webook-project/webook/webook/pkg/grpcx"
	"github.com/webook-project/webook/webook/pkg/otelx"
)

func main() {
	initViperV2Watch()
	shutdown := otelx.Init("feed")
	defer shutdown(context.Background())

	app := Init()
	for _, c := range app.consumers {
		if err := c.Start(); err != nil {
			panic(err)
		}
	}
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
	server    *grpcx.Server
	consumers []events.Consumer
}
