//go:build wireinject

package startup

import (
	"github.com/webook-project/webook/webook/tag/grpc"
	"github.com/webook-project/webook/webook/tag/repository/cache"
	"github.com/webook-project/webook/webook/tag/repository/dao"
	"github.com/webook-project/webook/webook/tag/service"
	"github.com/google/wire"
)

func InitGRPCService() *grpc.TagServiceServer {
	wire.Build(InitTestDB, InitRedis,
		InitLog,
		dao.NewGORMTagDAO,
		InitRepository,
		cache.NewRedisTagCache,
		service.NewTagService,
		grpc.NewTagServiceServer,
	)
	return new(grpc.TagServiceServer)
}
