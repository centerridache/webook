//go:build wireinject

package startup

import (
	"github.com/webook-project/webook/webook/account/grpc"
	"github.com/webook-project/webook/webook/account/repository"
	"github.com/webook-project/webook/webook/account/repository/dao"
	"github.com/webook-project/webook/webook/account/service"
	"github.com/google/wire"
)

func InitAccountService() *grpc.AccountServiceServer {
	wire.Build(InitTestDB,
		dao.NewCreditGORMDAO,
		repository.NewAccountRepository,
		service.NewAccountService,
		grpc.NewAccountServiceServer)
	return new(grpc.AccountServiceServer)
}
