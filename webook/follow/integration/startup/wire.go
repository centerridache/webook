//go:build wireinject

package startup

import (
	"github.com/webook-project/webook/webook/follow/grpc"
	"github.com/webook-project/webook/webook/follow/repository"
	"github.com/webook-project/webook/webook/follow/repository/cache"
	"github.com/webook-project/webook/webook/follow/repository/dao"
	"github.com/webook-project/webook/webook/follow/service"
	"github.com/google/wire"
)

func InitServer() *grpc.FollowServiceServer {
	wire.Build(
		InitRedis,
		InitLog,
		InitTestDB,
		dao.NewGORMFollowRelationDAO,
		cache.NewRedisFollowCache,
		repository.NewFollowRelationRepository,
		service.NewFollowRelationService,
		grpc.NewFollowRelationServiceServer,
	)
	return new(grpc.FollowServiceServer)
}
