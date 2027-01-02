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
	return svc.repo.ReplaceTopN(ctx, arts)
}

func (svc *BatchRankingService) topN(ctx context.Context) ([]domain.Article, error) {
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
			}
			return -1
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
		var intrMap map[int64]*intrv1.Interactive
		if intrs != nil {
			intrMap = intrs.Intrs
		}
		for _, art := range arts {
			var likeCnt int64
			if intr, ok := intrMap[art.Id]; ok && intr != nil {
				likeCnt = intr.LikeCnt
			}
			score := svc.scoreFunc(art.Utime, likeCnt)
			if topN.Len() < svc.n {
				_ = topN.Enqueue(Score{art: art, score: score})
			} else {
				val, _ := topN.Dequeue()
				if val.score < score {
					_ = topN.Enqueue(Score{art: art, score: score})
				} else {
					_ = topN.Enqueue(val)
				}
			}
		}
		if len(arts) < svc.batchSize ||
			now.Sub(arts[len(arts)-1].Utime).Hours() > 7*24 {
			break
		}
		offset += len(arts)
	}

	actualLen := topN.Len()
	res := make([]domain.Article, actualLen)
	for i := actualLen - 1; i >= 0; i-- {
		val, _ := topN.Dequeue()
		res[i] = val.art
	}
	return res, nil
}
