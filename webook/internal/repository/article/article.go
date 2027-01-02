package article

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	cache2 "github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/dao/article"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/ecodeclub/ekit/slice"
	"gorm.io/gorm"
)

type ArticleRepository interface {
	Create(ctx context.Context, art domain.Article) (int64, error)
	Update(ctx context.Context, art domain.Article) error
	// Sync 存储并同步文章，包括作者和阅读量
	Sync(ctx context.Context, art domain.Article) (int64, error)
	SyncStatus(ctx context.Context, id int64, author int64, status domain.ArticleStatus) error
	List(ctx context.Context, uid int64, offset int, limit int) ([]domain.Article, error)
	GetById(ctx context.Context, id int64) (domain.Article, error)
	GetPublishedById(ctx context.Context, id int64) (domain.Article, error)
	ListPub(ctx context.Context, start time.Time, offset int, limit int) ([]domain.Article, error)
	//FindById(ctx context.Context, id int64) domain.Article
}

type CachedArticleRepository struct {
	// 操作单一的库
	dao      article.ArticleDAO
	userRepo repository.UserRepository

	// SyncV1 用
	authorDAO article.ArticleAuthorDAO
	readerDAO article.ArticleReaderDAO

	// SyncV2 用
	db *gorm.DB

	cache cache2.ArticleCache
	l     logger.LoggerV1
}

func (repo *CachedArticleRepository) ListPub(ctx context.Context,
	start time.Time, offset int, limit int) ([]domain.Article, error) {
	res, err := repo.dao.ListPub(ctx, start, offset, limit)
	if err != nil {
		return nil, err
	}
	return slice.Map(res, func(idx int, src article.Article) domain.Article {
		return repo.toDomain(src)
	}), nil
}

func (repo *CachedArticleRepository) GetPublishedById(ctx context.Context, id int64) (domain.Article, error) {
	// 读取线上库数据，如果 content 放到了 OSS 上，就让前端去读 Content
	res, err := repo.cache.GetPub(ctx, id)
	if err == nil {
		return res, nil
	}
	art, err := repo.dao.GetPubById(ctx, id)
	if err != nil {
		return domain.Article{}, err
	}
	// 组装 user ，适合单体应用
	usr, userErr := repo.userRepo.FindById(ctx, art.AuthorId)
	author := domain.Author{Id: art.AuthorId}
	if userErr != nil {
		if repo.l != nil {
			repo.l.Warn("查询文章作者信息失败，跳过写入读者端缓存",
				logger.Int64("aid", art.Id),
				logger.Int64("author_id", art.AuthorId),
				logger.Error(userErr))
		}
	} else {
		author.Id = usr.Id
		author.Name = usr.Nickname
	}
	res = domain.Article{
		Id:      art.Id,
		Title:   art.Title,
		Status:  domain.ArticleStatus(art.Status),
		Content: art.Content,
		Author:  author,
		Ctime:   time.UnixMilli(art.Ctime),
		Utime:   time.UnixMilli(art.Utime),
	}
	// 仅在作者信息查询成功时回写缓存，避免写入 Author{Id:0, Name:""} 污染缓存
	if userErr == nil {
		baseCtx := context.WithoutCancel(ctx)
		go func() {
			cCtx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
			defer cancel()
			cacheErr := repo.cache.SetPub(cCtx, res)
			if cacheErr != nil && repo.l != nil {
				repo.l.Error("缓存已发表文章失败", logger.Error(cacheErr),
					logger.Int64("aid", res.Id))
			}
		}()
	}
	return res, nil
}

func (repo *CachedArticleRepository) GetById(ctx context.Context, id int64) (domain.Article, error) {
	cachedArt, err := repo.cache.Get(ctx, id)
	if err == nil {
		return cachedArt, nil
	}
	data, err := repo.dao.GetById(ctx, id)
	if err != nil {
		return domain.Article{}, err
	}
	return repo.toDomain(data), nil
}

func (repo *CachedArticleRepository) List(ctx context.Context, uid int64, offset int, limit int) ([]domain.Article, error) {
	// 在这个地方继承复杂的缓存方案
	// 只缓存这一页
	if offset == 0 && limit <= 100 {
		data, err := repo.cache.GetFirstPage(ctx, uid)
		if err == nil {
			baseCtx := context.WithoutCancel(ctx)
			go func() {
				cCtx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
				defer cancel()
				repo.preCache(cCtx, data)
			}()
			return data, err
		}
	}
	res, err := repo.dao.GetByAuthor(ctx, uid, offset, limit)
	if err != nil {
		return nil, err
	}
	data := slice.Map[article.Article, domain.Article](res, func(idx int, src article.Article) domain.Article {
		return repo.toDomain(src)
	})
	// 仅第一页且 limit <= 100 时回写第一页缓存与预加载；克隆切片避免与调用方发生并发读写竞态
	if offset == 0 && limit <= 100 {
		cachedCopy := make([]domain.Article, len(data))
		copy(cachedCopy, data)
		baseCtx := context.WithoutCancel(ctx)
		go func() {
			cCtx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
			defer cancel()
			cacheErr := repo.cache.SetFirstPage(cCtx, uid, cachedCopy)
			if cacheErr != nil && repo.l != nil {
				repo.l.Error("回写缓存失败", logger.Error(cacheErr))
			}
			repo.preCache(cCtx, cachedCopy)
		}()
	}
	return data, nil
}

func (repo *CachedArticleRepository) toDomain(art article.Article) domain.Article {
	return domain.Article{
		Id:      art.Id,
		Title:   art.Title,
		Status:  domain.ArticleStatus(art.Status),
		Content: art.Content,
		Author: domain.Author{
			Id: art.AuthorId,
		},
		Ctime: time.UnixMilli(art.Ctime),
		Utime: time.UnixMilli(art.Utime),
	}
}

func NewArticleRepository(dao article.ArticleDAO,
	c cache2.ArticleCache,
	userRepo repository.UserRepository,
	l logger.LoggerV1) ArticleRepository {
	return &CachedArticleRepository{
		dao:      dao,
		l:        l,
		cache:    c,
		userRepo: userRepo,
	}
}

func NewArticleRepositoryV1(authorDAO article.ArticleAuthorDAO,
	readerDAO article.ArticleReaderDAO) ArticleRepository {
	return &CachedArticleRepository{
		authorDAO: authorDAO,
		readerDAO: readerDAO,
	}
}

func (repo *CachedArticleRepository) SyncStatus(ctx context.Context,
	id, author int64, status domain.ArticleStatus) error {
	err := repo.dao.SyncStatus(ctx, author, id, status.ToUint8())
	if err != nil {
		return err
	}
	// 撤回/改状态后必须清缓存，否则 List 仍命中 article:first_page（约 10min）旧状态
	if err = repo.cache.DelFirstPage(ctx, author); err != nil {
		repo.l.Error("删除作者文章列表缓存失败",
			logger.Int64("author", author), logger.Int64("aid", id), logger.Error(err))
	}
	if err = repo.cache.DelPub(ctx, id); err != nil {
		repo.l.Error("删除读者端文章缓存失败",
			logger.Int64("aid", id), logger.Error(err))
	}
	return nil
}

func (repo *CachedArticleRepository) Sync(ctx context.Context,
	art domain.Article) (int64, error) {
	id, err := repo.dao.Sync(ctx, repo.toEntity(art))
	if err != nil {
		return 0, err
	}
	// 异步更新缓存：必须先清读者端缓存，否则 GetPublishedById 仍可能命中旧的半截 JSON；
	// 且必须用 Sync 返回的 id 写回 pubArt.Id，避免新建文章时 Id 仍为 0 导致写错 Redis key。
	baseCtx := context.WithoutCancel(ctx)
	go func(savedId int64) {
		cCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
		defer cancel()
		pubArt := art
		pubArt.Id = savedId
		author := pubArt.Author.Id
		cacheErr := repo.cache.DelFirstPage(cCtx, author)
		if cacheErr != nil {
			repo.l.Error("删除第一页缓存失败",
				logger.Int64("author", author), logger.Error(cacheErr))
		}
		cacheErr = repo.cache.DelPub(cCtx, savedId)
		if cacheErr != nil {
			repo.l.Error("删除读者端文章缓存失败",
				logger.Int64("aid", savedId), logger.Error(cacheErr))
		}
		user, userErr := repo.userRepo.FindById(cCtx, author)
		if userErr != nil {
			if repo.l != nil {
				repo.l.Error("提前设置缓存准备用户信息失败",
					logger.Int64("uid", author), logger.Error(userErr))
			}
			return
		}
		pubArt.Author = domain.Author{
			Id:   user.Id,
			Name: user.Nickname,
		}
		cacheErr = repo.cache.SetPub(cCtx, pubArt)
		if cacheErr != nil && repo.l != nil {
			repo.l.Error("提前设置缓存失败",
				logger.Int64("author", author), logger.Error(cacheErr))
		}
	}(id)
	return id, err
}

func (repo *CachedArticleRepository) SyncV2(ctx context.Context,
	art domain.Article) (int64, error) {
	tx := repo.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return 0, tx.Error
	}
	// 直接 defer Rollback
	// 如果我们后续 Commit 了，这里会得到一个错误，但是没关系
	defer tx.Rollback()
	authorDAO := article.NewGORMArticleDAO(tx)
	readerDAO := article.NewGORMArticleReaderDAO(tx)

	// 下面代码和 SyncV1 一模一样
	artn := repo.toEntity(art)
	var (
		id  = art.Id
		err error
	)
	if id == 0 {
		id, err = authorDAO.Insert(ctx, artn)
		if err != nil {
			return 0, err
		}
	} else {
		err = authorDAO.UpdateById(ctx, artn)
	}
	if err != nil {
		return 0, err
	}
	artn.Id = id
	err = readerDAO.UpsertV2(ctx, article.PublishedArticle(artn))
	if err != nil {
		// 依赖于 defer 来 rollback
		return 0, err
	}
	tx.Commit()
	return artn.Id, nil
}

func (repo *CachedArticleRepository) SyncV1(ctx context.Context,
	art domain.Article) (int64, error) {
	artn := repo.toEntity(art)
	var (
		id  = art.Id
		err error
	)
	if id == 0 {
		id, err = repo.authorDAO.Create(ctx, artn)
		if err != nil {
			return 0, err
		}
	} else {
		err = repo.authorDAO.UpdateById(ctx, artn)
	}
	if err != nil {
		return 0, err
	}
	artn.Id = id
	err = repo.readerDAO.Upsert(ctx, artn)
	return id, err
}

func (repo *CachedArticleRepository) Create(ctx context.Context,
	art domain.Article) (int64, error) {
	defer func() {
		repo.cache.DelFirstPage(ctx, art.Author.Id)
	}()
	return repo.dao.Insert(ctx, repo.toEntity(art))
}

func (c *CachedArticleRepository) Cache() cache.ArticleCache {
	return c.cache
}

func (repo *CachedArticleRepository) Update(ctx context.Context,
	art domain.Article) error {
	defer func() {
		repo.cache.DelFirstPage(ctx, art.Author.Id)
	}()
	return repo.dao.UpdateById(ctx, repo.toEntity(art))
}

func (repo *CachedArticleRepository) toEntity(art domain.Article) article.Article {
	return article.Article{
		Id:       art.Id,
		Title:    art.Title,
		Content:  art.Content,
		AuthorId: art.Author.Id,
		// 这一步，就是将领域状态转化为存储状态。
		// 这里我们就是直接转换，
		// 有些情况下，这里可能是借助一个 map 来转
		Status: uint8(art.Status),
	}
}

func (repo *CachedArticleRepository) preCache(ctx context.Context, data []domain.Article) {
	if len(data) > 0 && len(data[0].Content) < 1024*1024 {
		err := repo.cache.Set(ctx, data[0])
		if err != nil {
			repo.l.Error("预加载失败", logger.Error(err))
		}
	}
}

func (repo *CachedArticleRepository) ToDomain(art article.Article) domain.Article {
	return domain.Article{
		Id:      art.Id,
		Title:   art.Title,
		Status:  domain.ArticleStatus(art.Status),
		Content: art.Content,
		Author: domain.Author{
			Id: art.AuthorId,
		},
		Ctime: time.UnixMilli(art.Ctime),
		Utime: time.UnixMilli(art.Utime),
	}
}
