package article

import (
	"context"

	"github.com/webook-project/webook/webook/internal/domain"
)

type ArticleReaderRepository interface {
	// 有就更新，没有就新建，是 upsert 操作
	Save(ctx context.Context, art domain.Article) (int64, error)
	//Update(ctx context.Context, art domain.Article) error
}
