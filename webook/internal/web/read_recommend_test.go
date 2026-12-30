package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	intrmocks "github.com/webook-project/webook/webook/api/proto/gen/intr/v1/mocks"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	"github.com/webook-project/webook/webook/internal/web/middleware"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
)

type memSeenStore struct {
	mu   sync.Mutex
	data map[string]map[int64]bool
}

func newMemSeenStore() *memSeenStore {
	return &memSeenStore{data: make(map[string]map[int64]bool)}
}

func (m *memSeenStore) count(actorKey string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.data[actorKey])
}

func (m *memSeenStore) FilterSeen(_ context.Context, actorKey string, candidateIDs []int64) (map[int64]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := make(map[int64]bool)
	bucket := m.data[actorKey]
	for _, id := range candidateIDs {
		if bucket[id] {
			res[id] = true
		}
	}
	return res, nil
}

func (m *memSeenStore) MarkSeen(_ context.Context, actorKey string, articleIDs []int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data[actorKey] == nil {
		m.data[actorKey] = make(map[int64]bool)
	}
	for _, id := range articleIDs {
		m.data[actorKey][id] = true
	}
	return nil
}

func (m *memSeenStore) ResetSeen(_ context.Context, actorKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, actorKey)
	return nil
}

type stubCommentClient struct{}

func (s *stubCommentClient) GetCommentList(ctx context.Context, in *commentv1.CommentListRequest, opts ...grpc.CallOption) (*commentv1.CommentListResponse, error) {
	return &commentv1.CommentListResponse{
		Comments: []*commentv1.Comment{
			{Id: 1, Uid: 2, Biz: "article", Bizid: in.GetBizid(), Content: "公开可读的精彩评论"},
		},
	}, nil
}

func (s *stubCommentClient) DeleteComment(ctx context.Context, in *commentv1.DeleteCommentRequest, opts ...grpc.CallOption) (*commentv1.DeleteCommentResponse, error) {
	return &commentv1.DeleteCommentResponse{}, nil
}

func (s *stubCommentClient) CreateComment(ctx context.Context, in *commentv1.CreateCommentRequest, opts ...grpc.CallOption) (*commentv1.CreateCommentResponse, error) {
	return &commentv1.CreateCommentResponse{}, nil
}

func (s *stubCommentClient) GetMoreReplies(ctx context.Context, in *commentv1.GetMoreRepliesRequest, opts ...grpc.CallOption) (*commentv1.GetMoreRepliesResponse, error) {
	return &commentv1.GetMoreRepliesResponse{}, nil
}

func TestArticleHandler_PubDetail_AnonymousAndIntrDegradation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now()
	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(0)).Return(domain.Article{
		Id:      88,
		Title:   "匿名可读文章",
		Content: "<p>无需登录即可阅读正文</p>",
		Status:  domain.ArticleStatusPublished,
		Author:  domain.Author{Id: 2, Name: "小王"},
		Ctime:   now,
		Utime:   now,
	}, nil)

	incrDone := make(chan struct{}, 1)
	intrSvc := intrmocks.NewMockInteractiveServiceClient(ctrl)
	intrSvc.EXPECT().Get(gomock.Any(), gomock.Any()).Return(nil, errors.New("intr service unavailable"))
	intrSvc.EXPECT().IncrReadCnt(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ *intrv1.IncrReadCntRequest, _ ...grpc.CallOption) (*intrv1.IncrReadCntResponse, error) {
			incrDone <- struct{}{}
			return &intrv1.IncrReadCntResponse{}, nil
		},
	)

	seen := newMemSeenStore()
	hdl := NewArticleHandler(artSvc, intrSvc, logger.NopLogger{}, nil, nil, nil)
	hdl.SetSeenStore(seen)

	server := gin.New()
	server.Use(middleware.NewLoginJWTMiddlewareBuilder(nil).
		IgnoreGETPrefix("/articles/pub/").
		Build())
	hdl.RegisterRoutes(server)

	// 1. 匿名 GET /articles/pub/88 -> 200 OK 且正文正常返回、IsSelf 为 false
	req, _ := http.NewRequest(http.MethodGet, "/articles/pub/88", nil)
	req.Header.Set("X-Visitor-Id", "visitor-abc")
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		Code int       `json:"code"`
		Data ArticleVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	assert.Equal(t, 0, body.Code)
	assert.Equal(t, "匿名可读文章", body.Data.Title)
	assert.False(t, body.Data.IsSelf)
	assert.Equal(t, int64(0), body.Data.ViewerId)

	// 等待异步阅读计数完成，确保 ctrl.Finish() 不会与后台协程产生竞争
	select {
	case <-incrDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async IncrReadCnt")
	}

	// 2. 同前缀下的写接口 POST /articles/pub/like 匿名访问 -> 依然严格拦截返回 401
	likeReq, _ := http.NewRequest(http.MethodPost, "/articles/pub/like", bytes.NewBufferString(`{"id":88,"like":true}`))
	likeReq.Header.Set("Content-Type", "application/json")
	likeResp := httptest.NewRecorder()
	server.ServeHTTP(likeResp, likeReq)
	assert.Equal(t, http.StatusUnauthorized, likeResp.Code)
}

func TestArticleHandler_PubDetail_BlocksWithdrawnArticle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(99), int64(0)).Return(domain.Article{
		Id:     99,
		Title:  "已撤回的私密文章",
		Status: domain.ArticleStatusPrivate,
		Author: domain.Author{Id: 2},
	}, nil)

	hdl := NewArticleHandler(artSvc, nil, logger.NopLogger{}, nil, nil, nil)
	server := gin.New()
	hdl.RegisterRoutes(server)

	req, _ := http.NewRequest(http.MethodGet, "/articles/pub/99", nil)
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)

	var res Result
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
	assert.Equal(t, 4, res.Code)
}

func TestArticleHandler_Recommend_SeenFilterPrioritizesUnseen(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now()
	candidates := []domain.Article{
		{Id: 101, Title: "文章 101", Content: "内容 101", Status: domain.ArticleStatusPublished, Author: domain.Author{Id: 2}, Ctime: now, Utime: now},
		{Id: 102, Title: "文章 102", Content: "内容 102", Status: domain.ArticleStatusPublished, Author: domain.Author{Id: 2}, Ctime: now, Utime: now},
		{Id: 103, Title: "文章 103", Content: "内容 103", Status: domain.ArticleStatusPublished, Author: domain.Author{Id: 2}, Ctime: now, Utime: now},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().ListPub(gomock.Any(), gomock.Any(), 0, gomock.Any()).Return(candidates, nil).Times(2)

	intrSvc := intrmocks.NewMockInteractiveServiceClient(ctrl)
	intrSvc.EXPECT().GetByIds(gomock.Any(), gomock.Any()).Return(&intrv1.GetByIdsResponse{
		Intrs: map[int64]*intrv1.Interactive{
			101: {BizId: 101, LikeCnt: 5},
			102: {BizId: 102, LikeCnt: 20},
			103: {BizId: 103, LikeCnt: 50},
		},
	}, nil).Times(2)

	seen := newMemSeenStore()
	hdl := NewArticleHandler(artSvc, intrSvc, logger.NopLogger{}, nil, nil, nil)
	hdl.SetSeenStore(seen)

	server := gin.New()
	hdl.RegisterRoutes(server)

	// 第一次推荐（limit=2）：返回高分未读 [103, 102]
	req1, _ := http.NewRequest(http.MethodPost, "/articles/recommend", bytes.NewBufferString(`{"offset":0,"limit":2}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Visitor-Id", "v-test-1")
	resp1 := httptest.NewRecorder()
	server.ServeHTTP(resp1, req1)
	require.Equal(t, http.StatusOK, resp1.Code)

	var out1 struct {
		Code int         `json:"code"`
		Data []ArticleVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp1.Body.Bytes(), &out1))
	require.Len(t, out1.Data, 2)
	assert.Equal(t, int64(103), out1.Data[0].Id)
	assert.Equal(t, int64(102), out1.Data[1].Id)

	require.Eventually(t, func() bool {
		return seen.count("v:v-test-1") == 2
	}, time.Second, 5*time.Millisecond)

	// 第二次推荐（limit=2）：103 与 102 已曝光，未读的 101 必须排在第一位！
	req2, _ := http.NewRequest(http.MethodPost, "/articles/recommend", bytes.NewBufferString(`{"offset":0,"limit":2}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Visitor-Id", "v-test-1")
	resp2 := httptest.NewRecorder()
	server.ServeHTTP(resp2, req2)
	require.Equal(t, http.StatusOK, resp2.Code)

	var out2 struct {
		Code int         `json:"code"`
		Data []ArticleVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp2.Body.Bytes(), &out2))
	require.Len(t, out2.Data, 2)
	assert.Equal(t, int64(101), out2.Data[0].Id)
}

func TestCommentHandler_AnonymousReadList_CreateRequiresAuth(t *testing.T) {
	hdl := NewCommentHandler(&stubCommentClient{}, nil)
	server := gin.New()
	server.Use(middleware.NewLoginJWTMiddlewareBuilder(nil).
		IgnorePaths("/comments/list").
		Build())
	hdl.RegisterRoutes(server)

	listReq, _ := http.NewRequest(http.MethodPost, "/comments/list", bytes.NewBufferString(`{"biz":"article","biz_id":88,"min_id":0,"limit":20}`))
	listReq.Header.Set("Content-Type", "application/json")
	listResp := httptest.NewRecorder()
	server.ServeHTTP(listResp, listReq)
	require.Equal(t, http.StatusOK, listResp.Code)

	createReq, _ := http.NewRequest(http.MethodPost, "/comments/create", bytes.NewBufferString(`{"biz":"article","biz_id":88,"content":"hi"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createResp := httptest.NewRecorder()
	server.ServeHTTP(createResp, createReq)
	assert.Equal(t, http.StatusUnauthorized, createResp.Code)
}
