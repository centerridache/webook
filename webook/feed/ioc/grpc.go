package ioc

import (
	"github.com/spf13/viper"
	grpc2 "github.com/webook-project/webook/webook/feed/grpc"
	"github.com/webook-project/webook/webook/pkg/grpcx"
	grpcotel "github.com/webook-project/webook/webook/pkg/grpcx/otel"
	"github.com/webook-project/webook/webook/pkg/logger"
	clientv3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"
)

func InitGRPCxServer(l logger.LoggerV1,
	ecli *clientv3.Client,
	feedSvc *grpc2.FeedEventGrpcSvc) *grpcx.Server {
	type Config struct {
		Port     int    `yaml:"port"`
		EtcdAddr string `yaml:"etcdAddr"`
		EtcdTTL  int64  `yaml:"etcdTTL"`
	}
	var cfg Config
	if err := viper.UnmarshalKey("grpc.server", &cfg); err != nil {
		panic(err)
	}
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(grpcotel.UnaryServerInterceptor()))
	feedSvc.Register(server)
	return &grpcx.Server{
		Server:     server,
		Port:       cfg.Port,
		Name:       "feed",
		L:          l,
		EtcdTTL:    cfg.EtcdTTL,
		EtcdClient: ecli,
	}
}
