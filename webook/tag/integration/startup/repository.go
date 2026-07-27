package startup

import (
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/tag/repository"
	"github.com/webook-project/webook/webook/tag/repository/cache"
	"github.com/webook-project/webook/webook/tag/repository/dao"
)

func InitRepository(d dao.TagDAO, c cache.TagCache, l logger.LoggerV1) repository.TagRepository {
	return repository.NewTagRepository(d, c, l)
}
