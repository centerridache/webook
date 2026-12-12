package service

import (
	"context"
	"math"
	"time"

	"github.com/ecodeclub/ekit/queue"
	"github.com/ecodeclub/ekit/slice"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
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
			age := max(0, time.Since(t).Seconds())
			return float64(max(0, likeCnt-1)) / math.Pow(age+2, 1.5)
		},
	}
}

func (svc *BatchRankingService) TopN(ctx context.Context) error {
	arts, err := svc.topN(ctx)
	if err != nil {
		return err
	}
	// 存到redis
	return svc.repo.ReplaceTopN(ctx, arts)
}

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
		// ListPub returns newest first. Trim the boundary batch before scoring.
		for len(arts) > 0 && arts[len(arts)-1].Utime.Before(now.Add(-7*24*time.Hour)) {
			arts = arts[:len(arts)-1]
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
		for _, art := range arts {
			score := svc.scoreFunc(art.Utime, intrs.GetIntrs()[art.Id].GetLikeCnt())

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
		if len(arts) < svc.batchSize {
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
