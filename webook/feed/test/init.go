package test

import (
	"testing"

	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	followMocks "github.com/webook-project/webook/webook/api/proto/gen/follow/v1/mocks"
	"github.com/webook-project/webook/webook/feed/grpc"
	"github.com/webook-project/webook/webook/feed/ioc"
	"github.com/webook-project/webook/webook/feed/repository"
	"github.com/webook-project/webook/webook/feed/repository/cache"
	"github.com/webook-project/webook/webook/feed/repository/dao"
	"github.com/webook-project/webook/webook/feed/service"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func InitGrpcServer(t *testing.T) (feedv1.FeedSvcServer, *followMocks.MockFollowServiceClient, *gorm.DB) {
	loggerV1 := ioc.InitLogger()
	db := ioc.InitDB(loggerV1)
	feedPullEventDAO := dao.NewFeedPullEventDAO(db)
	feedPushEventDAO := dao.NewFeedPushEventDAO(db)
	cmdable := ioc.InitRedis()
	feedEventCache := cache.NewFeedEventCache(cmdable)
	feedEventRepo := repository.NewFeedEventRepo(feedPullEventDAO, feedPushEventDAO, feedEventCache)
	mockCtrl := gomock.NewController(t)
	followClient := followMocks.NewMockFollowServiceClient(mockCtrl)
	v := ioc.RegisterHandler(feedEventRepo, followClient)
	feedService := service.NewFeedService(feedEventRepo, v)
	feedEventGrpcSvc := grpc.NewFeedEventGrpcSvc(feedService)
	return feedEventGrpcSvc, followClient, db
}
