package service

import (
	"context"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	article2 "github.com/webook-project/webook/webook/internal/events/article"
	"github.com/webook-project/webook/webook/internal/repository/article"
	"github.com/webook-project/webook/webook/pkg/logger"
)

//go:generate mockgen -source=article.go -package=svcmocks -destination=mocks/article.mock.test.go ArticleService
type ArticleService interface {
	Save(ctx context.Context, art domain.Article) (int64, error)
	Publish(ctx context.Context, art domain.Article) (int64, error)
	PublishV1(ctx context.Context, art domain.Article) (int64, error)
	Withdraw(ctx context.Context, art domain.Article) error
	List(ctx context.Context, uid int64, offset int, limit int) ([]domain.Article, error)
	GetById(ctx context.Context, id int64) (domain.Article, error)
	GetPublishedById(ctx context.Context, id, uid int64) (domain.Article, error)
	ListPub(ctx context.Context, start time.Time, offset int, limit int) ([]domain.Article, error)
}

type articleService struct {
	repo article.ArticleRepository
	// 上下互斥，不能同时使用
	// V1 依靠两个不同的 repository 来解决这种跨表或者跨库的问题
	author   article.ArticleAuthorRepository
	reader   article.ArticleReaderRepository
	l        logger.LoggerV1
	producer article2.Producer
	ch       chan ReadInfo
}

func (a *articleService) ListPub(ctx context.Context,
	start time.Time, offset int, limit int) ([]domain.Article, error) {
	return a.repo.ListPub(ctx, start, offset, limit)
}

type ReadInfo struct {
	uid int64
	aid int64
}

func (a *articleService) GetPublishedById(ctx context.Context,
	id, uid int64) (domain.Article, error) {
	art, err := a.repo.GetPublishedById(ctx, id)
	if err == nil {
		baseCtx := context.WithoutCancel(ctx)
		if a.producer != nil {
			go func() {
				pubCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
				defer cancel()
				// 生产者也可以通过修改批量来提高性能
				er := a.producer.ProduceReadEvent(pubCtx, article2.ReadEvent{
					// 即便消费者要用 art 里面的数据
					// 让它去查询，不要再 events 里面带
					Uid: uid,
					Aid: id,
				})
				if er != nil {
					a.l.Error("记录阅读事件失败",
						logger.Int64("art_id", id),
						logger.Int64("uid", uid),
						logger.Error(er))
				}
			}()
		}
		// 仅在启用批量通道（NewArticleServiceV2）时投递，避免 ch == nil 时永久阻塞导致 Goroutine 泄漏
		if a.ch != nil {
			go func() {
				select {
				case a.ch <- ReadInfo{aid: id, uid: uid}:
				case <-time.After(time.Second):
				}
			}()
		}
	}
	return art, err
}

func (a *articleService) GetById(ctx context.Context, id int64) (domain.Article, error) {
	return a.repo.GetById(ctx, id)
}

func (a *articleService) List(ctx context.Context, uid int64, offset int, limit int) ([]domain.Article, error) {
	return a.repo.List(ctx, uid, offset, limit)
}

func (a *articleService) Withdraw(ctx context.Context, art domain.Article) error {
	err := a.repo.SyncStatus(ctx, art.Id, art.Author.Id, domain.ArticleStatusPrivate)
	if err != nil {
		return err
	}
	// 撤回后须同步 ES，否则索引仍为 status=2（已发布）会被搜到
	a.notifyArticleSearchSync(ctx, art.Id, domain.ArticleStatusPrivate)
	return nil
}

func (a *articleService) Publish(ctx context.Context, art domain.Article) (int64, error) {
	art.Status = domain.ArticleStatusPublished
	id, err := a.repo.Sync(ctx, art)
	if err != nil {
		return 0, err
	}
	a.notifyArticleSearchSync(ctx, id, domain.ArticleStatusPublished, art.Title, art.Content)
	a.notifyArticleFeedPublished(art.Author.Id, id, art.Title)
	return id, nil
}

// notifyArticleFeedPublished 异步向 Kafka 投递文章发表事件，驱动 feed 微服务推拉分发。
func (a *articleService) notifyArticleFeedPublished(uid, aid int64, title string) {
	if a.producer == nil || uid <= 0 || aid <= 0 {
		return
	}
	evt := article2.ArticleFeedPublishEvent{
		Uid:   uid,
		Aid:   aid,
		Title: title,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := a.producer.ProduceArticleFeedEvent(ctx, evt); err != nil {
			a.l.Error("投递文章 Feed 事件失败",
				logger.Int64("art_id", aid),
				logger.Int64("uid", uid),
				logger.Error(err))
		}
	}()
}

// notifyArticleSearchSync 通过 Kafka 更新 search/ES 中的文章状态（仅 status=2 可被搜到）。
func (a *articleService) notifyArticleSearchSync(ctx context.Context, id int64, status domain.ArticleStatus, titleContent ...string) {
	if a.producer == nil || id <= 0 {
		return
	}
	title, content := "", ""
	if len(titleContent) >= 2 {
		title, content = titleContent[0], titleContent[1]
	} else {
		art, err := a.repo.GetById(ctx, id)
		if err != nil {
			a.l.Error("同步搜索索引失败：查询文章失败",
				logger.Int64("art_id", id),
				logger.Error(err))
			return
		}
		title, content = art.Title, art.Content
	}
	evt := article2.ArticleSearchSyncEvent{
		Id:      id,
		Title:   title,
		Status:  int32(status),
		Content: content,
	}
	go func() {
		bg, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if er := a.producer.ProduceArticleSearchSyncEvent(bg, evt); er != nil {
			a.l.Error("同步搜索索引失败",
				logger.Int64("art_id", id),
				logger.Int32("status", int32(status)),
				logger.Error(er))
		}
	}()
}

func (a *articleService) PublishV1(ctx context.Context, art domain.Article) (int64, error) {
	var (
		id  = art.Id
		err error
	)
	if art.Id > 0 {
		err = a.author.Update(ctx, art)
	} else {
		id, err = a.author.Create(ctx, art)
	}
	if err != nil {
		return 0, err
	}
	// 确保制作库与线上库的 ID 相等
	// 这里以下的方法具有并发问题
	//art.Id = id
	//ok := a.reader.Exist(art.Id)
	//if ok {
	//	// 线上库已存在，更新
	//	a.reader.Update(ctx, art)
	//} else {
	//	// 线上库不存在，创建
	//	a.reader.Create(ctx, art)
	//}
	art.Id = id
	for i := 0; i < 3; i++ {
		time.Sleep(time.Second * time.Duration(i))
		id, err = a.reader.Save(ctx, art)
		if err == nil {
			break
		}
		a.l.Error("部分失败，保存到线上库失败",
			logger.Int64("art_id", art.Id),
			logger.Error(err))
	}
	if err != nil {
		a.l.Error("部分失败，重试彻底失败",
			logger.Int64("art_id", art.Id),
			logger.Error(err))
		// 接入告警系统，手动处理
		// 走异步，直接保存到本地文件
		// 走 Canal
		// 走 MQ

	}
	return id, err

}

func NewArticleService(repo article.ArticleRepository,
	l logger.LoggerV1,
	producer article2.Producer) ArticleService {
	return &articleService{
		repo:     repo,
		l:        l,
		producer: producer,
		//ch:       make(chan ReadInfo, 10),
	}
}

func NewArticleServiceV2(repo article.ArticleRepository,
	l logger.LoggerV1,
	producer article2.Producer) ArticleService {
	ch := make(chan ReadInfo, 10)
	go func() {
		for {
			uids := make([]int64, 0, 10)
			aids := make([]int64, 0, 10)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			for i := 0; i < 10; i++ {
				select {
				case info, ok := <-ch:
					if !ok {
						cancel()
						return
					}
					uids = append(uids, info.uid)
					aids = append(aids, info.aid)
				case <-ctx.Done():
					break
				}
			}
			cancel()
			ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			producer.ProduceReadEventV1(ctx, article2.ReadEventV1{
				Uids: uids,
				Aids: aids,
			})
			cancel()
		}
	}()
	return &articleService{
		repo:     repo,
		l:        l,
		producer: producer,
		ch:       ch,
	}
}

func NewArticleServiceV1(author article.ArticleAuthorRepository,
	reader article.ArticleReaderRepository,
	l logger.LoggerV1) ArticleService {
	return &articleService{author: author, reader: reader, l: l}
}

func (a *articleService) Save(ctx context.Context, art domain.Article) (int64, error) {
	art.Status = domain.ArticleStatusUnPublished
	if art.Id > 0 {
		err := a.repo.Update(ctx, art)
		return art.Id, err
	}
	return a.repo.Create(ctx, art)
}

func (a *articleService) update(ctx context.Context, art domain.Article) error {
	// 只要不更新 author_id
	// 性能较差

	//artInDB := a.repo.FindById(ctx, art.Id)
	//if art.Author.Id != artInDB.Author.Id {
	//	return errors.New("不是作者，不能更新")
	//}
	return a.repo.Update(ctx, art)
}
