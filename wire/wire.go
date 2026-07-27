//go:build wireinject

// 让wire 注入这里的代码
package wire

import (
	"github.com/webook-project/webook/wire/repository"
	"github.com/webook-project/webook/wire/repository/dao"
	"github.com/google/wire"
)

func InitRepository() *repository.UserRepository {
	// 这个方法传入各种组件的初始化方法
	wire.Build(
		repository.NewUserRepository,
		dao.NewUserDao,
		InitDB,
	)
	return new(repository.UserRepository)
}
