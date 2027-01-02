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

type stubFeedUnreadStore struct {
	counts  map[int64]int64
	cleared []int64
	getErr  error
	clrErr  error
}

func (s *stubFeedUnreadStore) Incr(_ context.Context, uid int64) error {
	if s.counts == nil {
		s.counts = make(map[int64]int64)
	}
	s.counts[uid]++
	return nil
}

func (s *stubFeedUnreadStore) Get(_ context.Context, uid int64) (int64, error) {
	if s.getErr != nil {
		return 0, s.getErr
	}
	return s.counts[uid], nil
}

func (s *stubFeedUnreadStore) Clear(_ context.Context, uid int64) error {
	if s.clrErr != nil {
		return s.clrErr
	}
	s.cleared = append(s.cleared, uid)
	delete(s.counts, uid)
	return nil
}

func TestFeedHandler_NoticeFilterIncludesCommentEvent(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now().Unix()
	feedCli := &stubFeedSvcClient{
		events: []*feedv1.FeedEvent{
			{
				Id:      301,
				Type:    "article_event",
				Ctime:   now,
				Content: `{"uid":"2","aid":"88","title":"普通发文"}`,
			},
			{
				Id:      302,
				Type:    "comment_event",
				Ctime:   now - 10,
				Content: `{"recipient":"1","commenter":"5","bizId":"88","biz":"article","title":"Go 架构实战","snippet":"这个设计太巧妙了！","is_reply":"true"}`,
			},
			{
				Id:      303,
				Type:    "like_event",
				Ctime:   now - 20,
				Content: `{"liked":"1","liker":"6","bizId":"88","biz":"article","title":"Go 架构实战"}`,
			},
			{
				Id:      304,
				Type:    "follow_event",
				Ctime:   now - 30,
				Content: `{"follower":"7","followee":"1"}`,
			},
		},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(0)).Return(domain.Article{
		Id:     88,
		Title:  "Go 架构实战",
		Status: domain.ArticleStatusPublished,
		Author: domain.Author{Id: 1},
	}, nil)

	userSvc := svcmocks.NewMockUserService(ctrl)
	userSvc.EXPECT().Profile(gomock.Any(), int64(5)).Return(domain.User{Id: 5, Nickname: "热心读者"}, nil)
	userSvc.EXPECT().Profile(gomock.Any(), int64(6)).Return(domain.User{Id: 6, Nickname: "点赞达人"}, nil)
	userSvc.EXPECT().Profile(gomock.Any(), int64(7)).Return(domain.User{Id: 7, Nickname: "新粉丝"}, nil)

	hdl := NewFeedHandler(feedCli, nil, artSvc, userSvc, nil, &logger.NopLogger{})
	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	req, err := http.NewRequest(http.MethodPost, "/feed/list", bytes.NewBufferString(`{"limit":10,"filter":"notice"}`))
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
	require.Len(t, body.Data.Items, 3)

	// comment_event first
	assert.Equal(t, "comment_event", body.Data.Items[0].Type)
	assert.Equal(t, int64(5), body.Data.Items[0].ActorID)
	assert.Equal(t, "热心读者", body.Data.Items[0].ActorName)
	assert.Equal(t, int64(88), body.Data.Items[0].ArticleID)
	assert.Equal(t, "Go 架构实战", body.Data.Items[0].ArticleTitle)
	assert.Equal(t, "这个设计太巧妙了！", body.Data.Items[0].CommentSnippet)
	assert.True(t, body.Data.Items[0].IsReply)

	assert.Equal(t, "like_event", body.Data.Items[1].Type)
	assert.Equal(t, "follow_event", body.Data.Items[2].Type)
}

func TestFeedHandler_UnreadAndMarkRead(t *testing.T) {
	unread := &stubFeedUnreadStore{
		counts: map[int64]int64{7: 4},
	}
	hdl := NewFeedHandler(nil, nil, nil, nil, nil, &logger.NopLogger{})
	hdl.SetUnreadStore(unread)

	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 7})
	})
	hdl.RegisterRoutes(server)

	// GET /feed/unread -> 4
	req1, err := http.NewRequest(http.MethodGet, "/feed/unread", nil)
	require.NoError(t, err)
	resp1 := httptest.NewRecorder()
	server.ServeHTTP(resp1, req1)
	require.Equal(t, http.StatusOK, resp1.Code)

	var unreadBody struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data FeedUnreadResp `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp1.Body.Bytes(), &unreadBody))
	assert.Equal(t, 0, unreadBody.Code)
	assert.Equal(t, "OK", unreadBody.Msg)
	assert.Equal(t, int64(4), unreadBody.Data.UnreadCount)

	// POST /feed/read with empty body -> clears unread count
	req2, err := http.NewRequest(http.MethodPost, "/feed/read", nil)
	require.NoError(t, err)
	resp2 := httptest.NewRecorder()
	server.ServeHTTP(resp2, req2)
	require.Equal(t, http.StatusOK, resp2.Code)

	var readBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	require.NoError(t, json.Unmarshal(resp2.Body.Bytes(), &readBody))
	assert.Equal(t, 0, readBody.Code)
	assert.Equal(t, "OK", readBody.Msg)
	assert.Equal(t, []int64{7}, unread.cleared)

	// GET /feed/unread -> 0
	req3, err := http.NewRequest(http.MethodGet, "/feed/unread", nil)
	require.NoError(t, err)
	resp3 := httptest.NewRecorder()
	server.ServeHTTP(resp3, req3)
	require.Equal(t, http.StatusOK, resp3.Code)
	require.NoError(t, json.Unmarshal(resp3.Body.Bytes(), &unreadBody))
	assert.Equal(t, int64(0), unreadBody.Data.UnreadCount)
}
