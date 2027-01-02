package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	intrmocks "github.com/webook-project/webook/webook/api/proto/gen/intr/v1/mocks"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	"go.uber.org/mock/gomock"
)

func TestRankingTopN(t *testing.T) {
	now := time.Now()
	testCases := []struct {
		name     string
		mock     func(crtl *gomock.Controller) (ArticleService, intrv1.InteractiveServiceClient)
		wantErr  error
		wantArts []domain.Article
	}{
		{
			name: "TopN",
			mock: func(crtl *gomock.Controller) (ArticleService, intrv1.InteractiveServiceClient) {
				artSvc := svcmocks.NewMockArticleService(crtl)
				artSvc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, 3).
					Return([]domain.Article{
						{Id: 1, Utime: now, Ctime: now},
						{Id: 2, Utime: now, Ctime: now},
						{Id: 3, Utime: now, Ctime: now},
					}, nil)
				artSvc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 3, 3).
					Return([]domain.Article{}, nil)

				intrSvc := intrmocks.NewMockInteractiveServiceClient(crtl)
				intrSvc.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{
					Biz: "article",
					Ids: []int64{1, 2, 3},
				}).Return(&intrv1.GetByIdsResponse{
					Intrs: map[int64]*intrv1.Interactive{
						1: {BizId: 1, LikeCnt: 1},
						2: {BizId: 2, LikeCnt: 2},
						3: {BizId: 3, LikeCnt: 3},
					},
				}, nil)
				return artSvc, intrSvc
			},
			wantArts: []domain.Article{
				{Id: 3, Utime: now, Ctime: now},
				{Id: 2, Utime: now, Ctime: now},
				{Id: 1, Utime: now, Ctime: now},
			},
		},
		{
			name: "互动数据为空时不中断任务，按点赞0打分",
			mock: func(crtl *gomock.Controller) (ArticleService, intrv1.InteractiveServiceClient) {
				artSvc := svcmocks.NewMockArticleService(crtl)
				artSvc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, 3).
					Return([]domain.Article{
						{Id: 10, Utime: now, Ctime: now},
						{Id: 11, Utime: now, Ctime: now},
					}, nil)

				intrSvc := intrmocks.NewMockInteractiveServiceClient(crtl)
				intrSvc.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{
					Biz: "article",
					Ids: []int64{10, 11},
				}).Return(&intrv1.GetByIdsResponse{
					Intrs: map[int64]*intrv1.Interactive{},
				}, nil)
				return artSvc, intrSvc
			},
			wantArts: []domain.Article{
				{Id: 11, Utime: now, Ctime: now},
				{Id: 10, Utime: now, Ctime: now},
			},
		},
		{
			name: "部分文章缺少互动记录时按0赞参与排序",
			mock: func(crtl *gomock.Controller) (ArticleService, intrv1.InteractiveServiceClient) {
				artSvc := svcmocks.NewMockArticleService(crtl)
				artSvc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, 3).
					Return([]domain.Article{
						{Id: 20, Utime: now, Ctime: now},
						{Id: 21, Utime: now, Ctime: now},
					}, nil)

				intrSvc := intrmocks.NewMockInteractiveServiceClient(crtl)
				intrSvc.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{
					Biz: "article",
					Ids: []int64{20, 21},
				}).Return(&intrv1.GetByIdsResponse{
					Intrs: map[int64]*intrv1.Interactive{
						21: {BizId: 21, LikeCnt: 5},
					},
				}, nil)
				return artSvc, intrSvc
			},
			wantArts: []domain.Article{
				{Id: 21, Utime: now, Ctime: now},
				{Id: 20, Utime: now, Ctime: now},
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			artSvc, intrSvc := tt.mock(ctrl)
			svc := NewBatchRankingService(artSvc, nil, intrSvc).(*BatchRankingService)

			svc.batchSize = 3
			svc.n = 3
			svc.scoreFunc = func(t time.Time, likeCnt int64) float64 {
				return float64(likeCnt)
			}

			arts, err := svc.topN(context.Background())
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, tt.wantArts, arts)
		})
	}
}
