//go:build wireinject

package startup

import (
	grpc2 "github.com/webook-project/webook/webook/comment/grpc"
	"github.com/webook-project/webook/webook/comment/repository"
	"github.com/webook-project/webook/webook/comment/repository/dao"
	"github.com/webook-project/webook/webook/comment/service"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/google/wire"
)

var serviceProviderSet = wire.NewSet(
	dao.NewCommentDAO,
	repository.NewCommentRepo,
	service.NewCommentSvc,
	grpc2.NewGrpcServer,
)

var thirdProvider = wire.NewSet(
	logger.NewNoOpLogger,
	InitTestDB,
)

func InitGRPCServer() *grpc2.CommentServiceServer {
	wire.Build(thirdProvider, serviceProviderSet)
	return new(grpc2.CommentServiceServer)
}
