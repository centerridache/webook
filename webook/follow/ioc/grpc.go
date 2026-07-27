package ioc

import (
	grpc2 "github.com/webook-project/webook/webook/follow/grpc"
	"github.com/webook-project/webook/webook/pkg/grpcx"
	grpcotel "github.com/webook-project/webook/webook/pkg/grpcx/otel"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
)

func InitGRPCxServer(followRelation *grpc2.FollowServiceServer, l logger.LoggerV1) *grpcx.Server {
	type Config struct {
		Port      int      `yaml:"port"`
		EtcdAddrs []string `yaml:"etcdAddrs"`
		EtcdTTL   int64    `yaml:"etcdTTL"`
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.server", &cfg)
	if err != nil {
		panic(err)
	}
	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(grpcotel.UnaryServerInterceptor()),
	)
	followRelation.Register(server)
	return &grpcx.Server{
		Server:    server,
		Port:      cfg.Port,
		Name:      "follow",
		L:         l,
		EtcdAddrs: cfg.EtcdAddrs,
		EtcdTTL:   cfg.EtcdTTL,
	}
}
