package web

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	intrmocks "github.com/webook-project/webook/webook/api/proto/gen/intr/v1/mocks"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"go.uber.org/mock/gomock"
)

func TestFeedPages(t *testing.T) {
	require.Equal(t, 0.5, feedFreshness(72*time.Hour))
	require.Equal(t, 1.0, feedFreshness(-time.Hour))
	ctrl := gomock.NewController(t)
	svc := svcmocks.NewMockArticleService(ctrl)
	intr := intrmocks.NewMockInteractiveServiceClient(ctrl)
	h := ArticleHandler{svc: svc, intrSvc: intr}
	svc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, 120).Return([]domain.Article{
		{Id: 1, Status: domain.ArticleStatusPublished}, {Id: 2, Status: domain.ArticleStatusPublished}, {Id: 3, Status: domain.ArticleStatusPrivate},
	}, nil).Times(3)
	intr.EXPECT().GetByIds(gomock.Any(), gomock.Any()).Return(&intrv1.GetByIdsResponse{}, nil).Times(3)
	for offset, want := range [][]int64{{2}, {1}, {}} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/", nil)
		r, err := h.Recommend(c, ListReq{Offset: offset, Limit: 1}, ijwt.UserClaims{})
		require.NoError(t, err)
		got := r.Data.([]ArticleVO)
		require.Len(t, got, len(want))
		for i, id := range want {
			require.Equal(t, id, got[i].Id)
		}
	}
}
