package ioc

import (
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	searchv1 "github.com/webook-project/webook/webook/api/proto/gen/search/v1"
	"github.com/spf13/viper"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/naming/resolver"
	"google.golang.org/grpc"
)

func InitEtcd() *clientv3.Client {
	var cfg clientv3.Config
	err := viper.UnmarshalKey("etcd", &cfg)
	if err != nil {
		panic(err)
	}
	cli, err := clientv3.New(cfg)
	if err != nil {
		panic(err)
	}
	return cli
}

// 真正的 gRPC 的客户端
func InitIntrGRPCClientV1(client *clientv3.Client) intrv1.InteractiveServiceClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.intr", &cfg)
	if err != nil {
		panic(err)
	}

	bd, err := resolver.NewBuilder(client)
	if err != nil {
		panic(err)
	}

	opts := grpcClientOpts(bd, cfg.Secure)
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, opts...)
	if err != nil {
		panic(err)
	}
	return intrv1.NewInteractiveServiceClient(cc)
}

// InitFollowGRPCClient 通过 etcd 发现 follow 微服务并创建 gRPC 客户端
func InitFollowGRPCClient(etcdClient *clientv3.Client) followv1.FollowServiceClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.follow", &cfg)
	if err != nil {
		panic(err)
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return followv1.NewFollowServiceClient(cc)
}

// InitCommentGRPCClient 通过 etcd 发现 comment 微服务并创建 gRPC 客户端
func InitCommentGRPCClient(etcdClient *clientv3.Client) commentv1.CommentServiceClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.comment", &cfg)
	if err != nil {
		panic(err)
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return commentv1.NewCommentServiceClient(cc)
}

func InitSearchGRPCClient(etcdClient *clientv3.Client) searchv1.SearchServiceClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.search", &cfg)
	if err != nil {
		panic(err)
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return searchv1.NewSearchServiceClient(cc)
}

// InitRewardGRPCClient 通过 etcd 发现 reward 微服务并创建 gRPC 客户端
func InitRewardGRPCClient(etcdClient *clientv3.Client) rewardv1.RewardServiceClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.reward", &cfg)
	if err != nil {
		panic(err)
	}
	if cfg.Name == "" {
		cfg.Name = "reward"
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return rewardv1.NewRewardServiceClient(cc)
}

// InitFeedGRPCClient 通过 etcd 发现 feed 微服务并创建 gRPC 客户端
func InitFeedGRPCClient(etcdClient *clientv3.Client) feedv1.FeedSvcClient {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	err := viper.UnmarshalKey("grpc.client.feed", &cfg)
	if err != nil {
		panic(err)
	}
	if cfg.Name == "" {
		cfg.Name = "feed"
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return feedv1.NewFeedSvcClient(cc)
}
