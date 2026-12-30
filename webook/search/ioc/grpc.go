package ioc

import (
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/grpcx"
	grpcotel "github.com/webook-project/webook/webook/pkg/grpcx/otel"
	"github.com/webook-project/webook/webook/pkg/logger"
	grpc2 "github.com/webook-project/webook/webook/search/grpc"
	clientv3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"
)

func InitGRPCxServer(syncRpc *grpc2.SyncServiceServer,
	searchRpc *grpc2.SearchServiceServer,
	ecli *clientv3.Client,
	l logger.LoggerV1) *grpcx.Server {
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
	syncRpc.Register(server)
	searchRpc.Register(server)
	return &grpcx.Server{
		Server:     server,
		Port:       cfg.Port,
		Name:       "search",
		L:          l,
		EtcdTTL:    cfg.EtcdTTL,
		EtcdClient: ecli,
	}
}
