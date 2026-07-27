package service

import (
	"context"
	"errors"
	"math"
	"time"

	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/ecodeclub/ekit/queue"
	"github.com/ecodeclub/ekit/slice"
)

type RankingService interface {
	TopN(ctx context.Context) error
}

type BatchRankingService struct {
	artSvc    ArticleService
	intrSvc   intrv1.InteractiveServiceClient
	repo      repository.RankingRepository
	batchSize int
	n         int

	// 这个Func 不能返回负数！
	scoreFunc func(t time.Time, likeCnt int64) float64
}

func NewBatchRankingService(artSvc ArticleService,
	repo repository.RankingRepository,
	intrSvc intrv1.InteractiveServiceClient) RankingService {
	return &BatchRankingService{
		artSvc:    artSvc,
		intrSvc:   intrSvc,
		batchSize: 100,
		n:         100,
		repo:      repo,
		scoreFunc: func(t time.Time, likeCnt int64) float64 {
			ms := time.Since(t).Seconds()
			return float64(likeCnt-1) / math.Pow(float64(ms+2), 1.5)
		},
	}
}

func (svc *BatchRankingService) TopN(ctx context.Context) error {
	arts, err := svc.topN(ctx)
	if err != nil {
		return err
	}
	// 存到redis
	svc.repo.ReplaceTopN(ctx, arts)
	return nil
}

// 剥离出的方法，方便测试
//func (svc *BatchRankingService) topN(ctx context.Context) ([]domain.Article, error) {
//	offset := 0
//	type Score struct {
//		art   domain.Article
//		score float64
//	}
//	topN := queue.NewPriorityQueue[Score](svc.n,
//		func(src Score, dst Score) int {
//			if src.score > dst.score {
//				return 1
//			} else if src.score == dst.score {
//				return 0
//			} else {
//				return -1
//			}
//		})
//	for {
//		arts, err := svc.artSvc.ListPub(ctx, offset, svc.batchSize)
//		if err != nil {
//			return nil, err
//		}
//		if len(arts) == 0 {
//			break
//		}
//		ids := slice.Map[domain.Article, int64](arts,
//			func(idx int, src domain.Article) int64 {
//				return src.Id
//			})
//		intrs, err := svc.intrSvc.GetByIds(ctx, "article", ids)
//		if err != nil {
//			return nil, err
//		}
//		// 合并计算score
//		// 排序
//		for _, art := range arts {
//			intr, ok := intrs[art.Id]
//			if !ok {
//				// 这种不可能是热榜
//				continue
//			}
//			likeCnt := intr.LikeCnt
//			score := svc.scoreFunc(art.Utime, likeCnt)
//			// 考虑，这个 score 在不在前一百名
//			// 拿到热度最低的
//			err = topN.Enqueue(Score{
//				art:   art,
//				score: score,
//			})
//			if err == queue.ErrOutOfCapacity {
//				return nil, err
//			}
//			// 这种写法 要求 topN已经满了
//			val, _ := topN.Dequeue()
//			if val.score < score {
//				topN.Enqueue(Score{
//					art:   art,
//					score: score,
//				})
//			}
//		}
//		// 一批处理完，要不要进入下一批，怎么知道还有没有
//		if len(arts) < svc.batchSize {
//			// 一批没有取够，就没有下一批了
//			break
//		}
//		// 更新 offset
//		offset = offset + len(arts)
//	}
//	// 得到结果
//	res := make([]domain.Article, svc.n)
//	for i := svc.n - 1; i >= 0; i-- {
//		val, err := topN.Dequeue()
//		if err != nil {
//			// 取完了 不够 n 个
//			break
//		}
//		res[i] = val.art
//	}
//	return res, nil
//}

func (svc *BatchRankingService) topN(ctx context.Context) ([]domain.Article, error) {
	// 只取七天内的数据
	now := time.Now()
	offset := 0
	type Score struct {
		art   domain.Article
		score float64
	}
	topN := queue.NewPriorityQueue[Score](svc.n,
		func(src Score, dst Score) int {
			if src.score > dst.score {
				return 1
			} else if src.score == dst.score {
				return 0
			} else {
				return -1
			}
		})
	for {
		arts, err := svc.artSvc.ListPub(ctx, now, offset, svc.batchSize)
		if err != nil {
			return nil, err
		}
		if len(arts) == 0 {
			break
		}
		ids := slice.Map[domain.Article, int64](arts,
			func(idx int, src domain.Article) int64 {
				return src.Id
			})
		intrs, err := svc.intrSvc.GetByIds(ctx, &intrv1.GetByIdsRequest{
			Biz: "article",
			Ids: ids,
		})
		if err != nil {
			return nil, err
		}
		if len(intrs.Intrs) == 0 {
			return nil, errors.New("没有互动数据")
		}
		for _, art := range arts {
			intr, ok := intrs.Intrs[art.Id]
			if !ok {
				continue
			}
			score := svc.scoreFunc(art.Utime, intr.LikeCnt)

			// 热榜 TopN 队列维护逻辑
			if topN.Len() < svc.n {
				_ = topN.Enqueue(Score{art: art, score: score})
			} else {
				val, _ := topN.Dequeue() // 弹出当前队列中分数最低的
				if val.score < score {
					_ = topN.Enqueue(Score{art: art, score: score}) // 新的更高，新晋入队
				} else {
					_ = topN.Enqueue(val) // 老的依然能打，放回去
				}
			}
		}
		if len(arts) < svc.batchSize ||
			now.Sub(arts[len(arts)-1].Utime).Hours() > 7*24 {
			// 取到七天前的数据就可以中断了
			break
		}
		offset = offset + len(arts)
	}

	// 修正：根据实际存留的元素个数创建切片，避免越界 Panic
	actualLen := topN.Len()
	res := make([]domain.Article, actualLen)
	for i := actualLen - 1; i >= 0; i-- {
		val, _ := topN.Dequeue()
		res[i] = val.art
	}
	return res, nil
}
