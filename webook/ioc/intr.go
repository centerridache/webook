package ioc

import (
	"github.com/spf13/viper"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	searchv1 "github.com/webook-project/webook/webook/api/proto/gen/search/v1"
	tagv1 "github.com/webook-project/webook/webook/api/proto/gen/tag/v1"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/naming/resolver"
	"google.golang.org/grpc"
)

func InitEtcd() *clientv3.Client {
	var cfg clientv3.Config
	if err := viper.UnmarshalKey("etcd", &cfg); err != nil {
		panic(err)
	}
	cli, err := clientv3.New(cfg)
	if err != nil {
		panic(err)
	}
	return cli
}

func dialEtcdService(etcdClient *clientv3.Client, viperKey, defaultName string) *grpc.ClientConn {
	type Config struct {
		Secure bool
		Name   string
	}
	var cfg Config
	if err := viper.UnmarshalKey(viperKey, &cfg); err != nil {
		panic(err)
	}
	if cfg.Name == "" {
		cfg.Name = defaultName
	}
	bd, err := resolver.NewBuilder(etcdClient)
	if err != nil {
		panic(err)
	}
	cc, err := grpc.NewClient("etcd:///service/"+cfg.Name, grpcClientOpts(bd, cfg.Secure)...)
	if err != nil {
		panic(err)
	}
	return cc
}

func InitIntrGRPCClientV1(etcdClient *clientv3.Client) intrv1.InteractiveServiceClient {
	return intrv1.NewInteractiveServiceClient(dialEtcdService(etcdClient, "grpc.client.intr", "interactive"))
}

func InitFollowGRPCClient(etcdClient *clientv3.Client) followv1.FollowServiceClient {
	return followv1.NewFollowServiceClient(dialEtcdService(etcdClient, "grpc.client.follow", "follow"))
}

func InitCommentGRPCClient(etcdClient *clientv3.Client) commentv1.CommentServiceClient {
	return commentv1.NewCommentServiceClient(dialEtcdService(etcdClient, "grpc.client.comment", "comment"))
}

func InitSearchGRPCClient(etcdClient *clientv3.Client) searchv1.SearchServiceClient {
	return searchv1.NewSearchServiceClient(dialEtcdService(etcdClient, "grpc.client.search", "search"))
}

func InitRewardGRPCClient(etcdClient *clientv3.Client) rewardv1.RewardServiceClient {
	return rewardv1.NewRewardServiceClient(dialEtcdService(etcdClient, "grpc.client.reward", "reward"))
}

func InitFeedGRPCClient(etcdClient *clientv3.Client) feedv1.FeedSvcClient {
	return feedv1.NewFeedSvcClient(dialEtcdService(etcdClient, "grpc.client.feed", "feed"))
}

func InitTagGRPCClient(etcdClient *clientv3.Client) tagv1.TagServiceClient {
	return tagv1.NewTagServiceClient(dialEtcdService(etcdClient, "grpc.client.tag", "tag"))
}
