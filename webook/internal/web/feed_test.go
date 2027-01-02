package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
)

type stubFeedSvcClient struct {
	events []*feedv1.FeedEvent
}

func (s *stubFeedSvcClient) CreateFeedEvent(ctx context.Context, in *feedv1.CreateFeedEventRequest, opts ...grpc.CallOption) (*feedv1.CreateFeedEventResponse, error) {
	return &feedv1.CreateFeedEventResponse{}, nil
}

func (s *stubFeedSvcClient) FindFeedEvents(ctx context.Context, in *feedv1.FindFeedEventsRequest, opts ...grpc.CallOption) (*feedv1.FindFeedEventsResponse, error) {
	return &feedv1.FindFeedEventsResponse{FeedEvents: s.events}, nil
}

func TestFeedHandler_List(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now().Unix()
	feedCli := &stubFeedSvcClient{
		events: []*feedv1.FeedEvent{
			{
				Id:      101,
				Type:    "article_event",
				Ctime:   now,
				Content: `{"uid":"2","aid":"88","title":"Go 推拉结合 Feed 架构实践"}`,
			},
			{
				Id:      102,
				Type:    "follow_event",
				Ctime:   now - 60,
				Content: `{"follower":"3","followee":"1"}`,
			},
		},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(0)).Return(domain.Article{
		Id:      88,
		Title:   "Go 推拉结合 Feed 架构实践",
		Content: "<p>深入剖析写扩散与读扩散在百万粉丝场景下的动态切换。</p>",
		Status:  domain.ArticleStatusPublished,
		Author:  domain.Author{Id: 2, Name: "架构师小王"},
	}, nil)

	userSvc := svcmocks.NewMockUserService(ctrl)
	userSvc.EXPECT().Profile(gomock.Any(), int64(2)).Return(domain.User{Id: 2, Nickname: "架构师小王"}, nil)
	userSvc.EXPECT().Profile(gomock.Any(), int64(3)).Return(domain.User{Id: 3, Nickname: "读者阿明"}, nil)

	hdl := NewFeedHandler(feedCli, nil, artSvc, userSvc, nil, &logger.NopLogger{})

	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	req, err := http.NewRequest(http.MethodPost, "/feed/list", bytes.NewBufferString(`{"limit":10,"filter":"all"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		Code int          `json:"code"`
		Data FeedListResp `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	assert.Equal(t, 0, body.Code)
	require.Len(t, body.Data.Items, 2)
	assert.Equal(t, "article_event", body.Data.Items[0].Type)
	assert.Equal(t, "架构师小王", body.Data.Items[0].ActorName)
	assert.Equal(t, "Go 推拉结合 Feed 架构实践", body.Data.Items[0].ArticleTitle)
	assert.Contains(t, body.Data.Items[0].ArticleBrief, "深入剖析写扩散与读扩散")
	assert.Equal(t, "follow_event", body.Data.Items[1].Type)
	assert.Equal(t, "读者阿明", body.Data.Items[1].ActorName)
}

func TestFeedHandler_List_HidesUnpublishedAndWithdrawnArticles(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now().Unix()
	feedCli := &stubFeedSvcClient{
		events: []*feedv1.FeedEvent{
			{
				Id:      201,
				Type:    "article_event",
				Ctime:   now,
				Content: `{"uid":"2","aid":"91","title":"已撤回文章"}`,
			},
			{
				Id:      202,
				Type:    "like_event",
				Ctime:   now - 30,
				Content: `{"liker":"3","bizId":"92"}`,
			},
		},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(91), int64(0)).Return(domain.Article{
		Id:     91,
		Title:  "草稿标题绝不能泄漏",
		Status: domain.ArticleStatusPrivate,
	}, nil)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(92), int64(0)).Return(domain.Article{}, assert.AnError)

	userSvc := svcmocks.NewMockUserService(ctrl)
	userSvc.EXPECT().Profile(gomock.Any(), gomock.Any()).Return(domain.User{Id: 2, Nickname: "作者"}, nil).AnyTimes()

	hdl := NewFeedHandler(feedCli, nil, artSvc, userSvc, nil, &logger.NopLogger{})
	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	req, err := http.NewRequest(http.MethodPost, "/feed/list", bytes.NewBufferString(`{"limit":10,"filter":"all"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		Code int          `json:"code"`
		Data FeedListResp `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	assert.Empty(t, body.Data.Items)
	assert.NotContains(t, resp.Body.String(), "草稿标题绝不能泄漏")
}
