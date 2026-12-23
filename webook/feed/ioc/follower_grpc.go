package ioc

import (
	"github.com/spf13/viper"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/naming/resolver"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func InitFollowClient(etcdClient *clientv3.Client) followv1.FollowServiceClient {
	type config struct {
		Target string `yaml:"target"`
	}
	var cfg config
	err := viper.UnmarshalKey("grpc.client.feed", &cfg)
	if err != nil {
		panic(err)
	}
	if cfg.Target == "" {
		cfg.Target = "etcd:///service/follow"
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	conn, err := grpc.NewClient(
		cfg.Target,
		grpc.WithResolvers(bd),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		panic(err)
	}
	return followv1.NewFollowServiceClient(conn)
}
