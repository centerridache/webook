package main

import (
	"context"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/otelx"
)

func main() {
	initViperV2Watch()
	shutdown := otelx.Init("reward")
	defer shutdown(context.Background())

	app := Init()
	for _, c := range app.Consumers {
		if err := c.Start(); err != nil {
			panic(err)
		}
	}
	if err := app.GRPCServer.Serve(); err != nil {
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
