package main

import (
	"fmt"

	"github.com/webook-project/webook/webook/pkg/grpcx"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

func main() {
	initViperV2Watch()
	app := Init()
	err := app.server.Serve()
	//fmt.Println("etcd endpoints:", )
	fmt.Println("etcd endpoints:", viper.GetStringSlice("etcd.endpoints"))
	if err != nil {
		panic(err)
	}
}

func initViperV2Watch() {
	cfile := pflag.String("config",
		"config/dev.yaml", "配置文件路径")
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
