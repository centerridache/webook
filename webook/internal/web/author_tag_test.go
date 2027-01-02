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
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	followmocks "github.com/webook-project/webook/webook/api/proto/gen/follow/v1/mocks"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	intrmocks "github.com/webook-project/webook/webook/api/proto/gen/intr/v1/mocks"
	tagv1 "github.com/webook-project/webook/webook/api/proto/gen/tag/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
)

type stubTagSvcClient struct {
	userTags map[int64][]*tagv1.Tag
	bizTags  map[int64][]*tagv1.Tag
	nextID   int64
}

func (s *stubTagSvcClient) CreateTag(ctx context.Context, in *tagv1.CreateTagRequest, opts ...grpc.CallOption) (*tagv1.CreateTagResponse, error) {
	s.nextID++
	t := &tagv1.Tag{Id: s.nextID, Name: in.GetName(), Uid: in.GetUid()}
	s.userTags[in.GetUid()] = append(s.userTags[in.GetUid()], t)
	return &tagv1.CreateTagResponse{Tag: t}, nil
}

func (s *stubTagSvcClient) AttachTags(ctx context.Context, in *tagv1.AttachTagsRequest, opts ...grpc.CallOption) (*tagv1.AttachTagsResponse, error) {
	var attached []*tagv1.Tag
	for _, tid := range in.GetTids() {
		for _, ut := range s.userTags[in.GetUid()] {
			if ut.GetId() == tid {
				attached = append(attached, ut)
			}
		}
	}
	s.bizTags[in.GetBizId()] = attached
	return &tagv1.AttachTagsResponse{}, nil
}

func (s *stubTagSvcClient) GetTags(ctx context.Context, in *tagv1.GetTagsRequest, opts ...grpc.CallOption) (*tagv1.GetTagsResponse, error) {
	return &tagv1.GetTagsResponse{Tag: s.userTags[in.GetUid()]}, nil
}

func (s *stubTagSvcClient) GetBizTags(ctx context.Context, in *tagv1.GetBizTagsRequest, opts ...grpc.CallOption) (*tagv1.GetBizTagsResponse, error) {
	return &tagv1.GetBizTagsResponse{Tags: s.bizTags[in.GetBizId()]}, nil
}

func TestAuthorTagHandler_CreateAndAttach_IDORGuard(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tagCli := &stubTagSvcClient{
		userTags: make(map[int64][]*tagv1.Tag),
		bizTags:  make(map[int64][]*tagv1.Tag),
		nextID:   10,
	}
	artSvc := svcmocks.NewMockArticleService(ctrl)
	// 文章 100 属于作者 uid=2，当前操作者为 uid=1 -> 必须拦截越权绑定
	artSvc.EXPECT().GetById(gomock.Any(), int64(100)).Return(domain.Article{
		Id:     100,
		Title:  "他人作品",
		Author: domain.Author{Id: 2},
	}, nil)
	// 文章 101 属于当前操作者 uid=1 -> 允许绑定
	artSvc.EXPECT().GetById(gomock.Any(), int64(101)).Return(domain.Article{
		Id:     101,
		Title:  "我的作品",
		Author: domain.Author{Id: 1},
	}, nil)

	hdl := NewAuthorTagHandler(tagCli, nil, artSvc, nil, nil, logger.NopLogger{})
	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	// 1. 创建标签「Go 微服务」
	createReq, _ := http.NewRequest(http.MethodPost, "/tags/create", bytes.NewBufferString(`{"name":"Go 微服务"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createResp := httptest.NewRecorder()
	server.ServeHTTP(createResp, createReq)
	require.Equal(t, http.StatusOK, createResp.Code)
	var created struct {
		Code int   `json:"code"`
		Data TagVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(createResp.Body.Bytes(), &created))
	assert.Equal(t, 0, created.Code)
	assert.Equal(t, int64(11), created.Data.Id)

	// 2. 尝试给他人文章 (id=100) 打标签 -> 拦截返回 Code=4
	idorReq, _ := http.NewRequest(http.MethodPost, "/tags/attach", bytes.NewBufferString(`{"biz":"article","biz_id":100,"tids":[11]}`))
	idorReq.Header.Set("Content-Type", "application/json")
	idorResp := httptest.NewRecorder()
	server.ServeHTTP(idorResp, idorReq)
	var idorRes Result
	require.NoError(t, json.Unmarshal(idorResp.Body.Bytes(), &idorRes))
	assert.Equal(t, 4, idorRes.Code)
	assert.Contains(t, idorRes.Msg, "无权")

	// 3. 给本人文章 (id=101) 打标签 -> 成功
	okReq, _ := http.NewRequest(http.MethodPost, "/tags/attach", bytes.NewBufferString(`{"biz":"article","biz_id":101,"tids":[11]}`))
	okReq.Header.Set("Content-Type", "application/json")
	okResp := httptest.NewRecorder()
	server.ServeHTTP(okResp, okReq)
	var okRes Result
	require.NoError(t, json.Unmarshal(okResp.Body.Bytes(), &okRes))
	assert.Equal(t, 0, okRes.Code)
}

func TestAuthorTagHandler_PublicProfileAndPublishedFilter(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tagCli := &stubTagSvcClient{
		userTags: map[int64][]*tagv1.Tag{
			2: {
				{Id: 21, Name: "分布式架构", Uid: 2},
				{Id: 22, Name: "性能优化", Uid: 2},
			},
		},
		bizTags: map[int64][]*tagv1.Tag{
			501: {{Id: 21, Name: "分布式架构", Uid: 2}},
			502: {{Id: 22, Name: "性能优化", Uid: 2}},
		},
	}

	now := time.Now()
	userSvc := svcmocks.NewMockUserService(ctrl)
	userSvc.EXPECT().Profile(gomock.Any(), int64(2)).Return(domain.User{
		Id:       2,
		Nickname: "云原生阿哲",
		AboutMe:  "专注高并发 Go 微服务与可观测性",
		Email:    "secret@private.com",
		Phone:    "13800138000",
		Password: "hashed-secret-password",
		Ctime:    now,
	}, nil)

	authorArticles := []domain.Article{
		{Id: 501, Title: "OpenTelemetry 全链路实战", Content: "<p>深入解析 W3C TraceContext 传播。</p>", Status: domain.ArticleStatusPublished, Ctime: now, Utime: now},
		{Id: 502, Title: "Redis Lua 滑动窗口限流", Content: "<p>原子脚本防刷实践。</p>", Status: domain.ArticleStatusPublished, Ctime: now, Utime: now},
		{Id: 503, Title: "未公开的私密草稿", Content: "<p>绝不可对外展示。</p>", Status: domain.ArticleStatusUnPublished, Ctime: now, Utime: now},
		{Id: 504, Title: "已撤回的旧文章", Content: "<p>同样不可对外展示。</p>", Status: domain.ArticleStatusPrivate, Ctime: now, Utime: now},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	artSvc.EXPECT().List(gomock.Any(), int64(2), 0, 100).Return(authorArticles, nil).Times(2)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(501), int64(0)).Return(authorArticles[0], nil)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(502), int64(0)).Return(authorArticles[1], nil)

	followSvc := followmocks.NewMockFollowServiceClient(ctrl)
	followSvc.EXPECT().GetFollowStatic(gomock.Any(), &followv1.GetFollowStaticRequest{Followee: 2}).Return(&followv1.GetFollowStaticResponse{
		FollowStatic: &followv1.FollowStatic{Followers: 128, Followees: 16},
	}, nil)
	followSvc.EXPECT().FollowInfo(gomock.Any(), &followv1.FollowInfoRequest{Follower: 1, Followee: 2}).Return(&followv1.FollowInfoResponse{
		FollowRelation: &followv1.FollowRelation{Id: 9, Follower: 1, Followee: 2},
	}, nil)

	intrSvc := intrmocks.NewMockInteractiveServiceClient(ctrl)
	intrSvc.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{
		Biz: "article",
		Ids: []int64{501, 502},
	}).Return(&intrv1.GetByIdsResponse{
		Intrs: map[int64]*intrv1.Interactive{
			501: {BizId: 501, ReadCnt: 300, LikeCnt: 45, CollectCnt: 12},
			502: {BizId: 502, ReadCnt: 200, LikeCnt: 30, CollectCnt: 8},
		},
	}, nil)
	intrSvc.EXPECT().GetByIds(gomock.Any(), &intrv1.GetByIdsRequest{
		Biz: "article",
		Ids: []int64{501},
	}).Return(&intrv1.GetByIdsResponse{
		Intrs: map[int64]*intrv1.Interactive{
			501: {BizId: 501, ReadCnt: 300, LikeCnt: 45, CollectCnt: 12},
		},
	}, nil)

	hdl := NewAuthorTagHandler(tagCli, userSvc, artSvc, followSvc, intrSvc, logger.NopLogger{})
	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	// 1. 获取作者公开主页聚合信息（验证脱敏、粉丝数、总阅读获赞、已关注状态）
	profReq, _ := http.NewRequest(http.MethodGet, "/authors/profile?id=2", nil)
	profResp := httptest.NewRecorder()
	server.ServeHTTP(profResp, profReq)
	require.Equal(t, http.StatusOK, profResp.Code)
	rawJSON := profResp.Body.String()
	assert.NotContains(t, rawJSON, "secret@private.com")
	assert.NotContains(t, rawJSON, "13800138000")
	assert.NotContains(t, rawJSON, "hashed-secret-password")

	var profBody struct {
		Code int             `json:"code"`
		Data AuthorProfileVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(profResp.Body.Bytes(), &profBody))
	assert.Equal(t, 0, profBody.Code)
	assert.Equal(t, "云原生阿哲", profBody.Data.Nickname)
	assert.Equal(t, int64(128), profBody.Data.Followers)
	assert.True(t, profBody.Data.Followed)
	assert.Equal(t, 2, profBody.Data.PublishedCount)
	assert.Equal(t, int64(500), profBody.Data.TotalReads)
	assert.Equal(t, int64(75), profBody.Data.TotalLikes)
	assert.Len(t, profBody.Data.Tags, 2)

	// 2. 按标签 tag_id=21 筛选公开作品（草稿 503、撤回 504 以及其他标签 502 均不出现）
	artReq, _ := http.NewRequest(http.MethodPost, "/authors/articles", bytes.NewBufferString(`{"author_id":2,"tag_id":21,"offset":0,"limit":10}`))
	artReq.Header.Set("Content-Type", "application/json")
	artResp := httptest.NewRecorder()
	server.ServeHTTP(artResp, artReq)
	require.Equal(t, http.StatusOK, artResp.Code)

	var artBody struct {
		Code int                `json:"code"`
		Data AuthorArticlesResp `json:"data"`
	}
	require.NoError(t, json.Unmarshal(artResp.Body.Bytes(), &artBody))
	assert.Equal(t, 0, artBody.Code)
	assert.Equal(t, 1, artBody.Data.Total)
	require.Len(t, artBody.Data.Items, 1)
	assert.Equal(t, int64(501), artBody.Data.Items[0].Id)
	assert.Equal(t, "OpenTelemetry 全链路实战", artBody.Data.Items[0].Title)
	assert.Equal(t, int64(300), artBody.Data.Items[0].ReadCnt)
}

func TestAuthorTagHandler_GetBizTags_IgnoresSpoofedAuthorIdAndAttachBizAllowlist(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tagCli := &stubTagSvcClient{
		userTags: map[int64][]*tagv1.Tag{
			2: {{Id: 31, Name: "私密标签", Uid: 2}},
		},
		bizTags: map[int64][]*tagv1.Tag{
			601: {{Id: 31, Name: "私密标签", Uid: 2}},
			602: {{Id: 31, Name: "公开标签", Uid: 2}},
		},
	}

	artSvc := svcmocks.NewMockArticleService(ctrl)
	// 访客 uid=1 伪造 author_id=2 尝试读取作者 2 的草稿 601 标签 -> 必须忽略 req.AuthorId 并返回空列表
	artSvc.EXPECT().GetById(gomock.Any(), int64(601)).Return(domain.Article{
		Id:     601,
		Status: domain.ArticleStatusUnPublished,
		Author: domain.Author{Id: 2},
	}, nil)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(601), int64(1)).Return(domain.Article{}, assert.AnError)

	// 访客 uid=1 读取已发布文章 602 -> 允许
	artSvc.EXPECT().GetById(gomock.Any(), int64(602)).Return(domain.Article{
		Id:     602,
		Status: domain.ArticleStatusPublished,
		Author: domain.Author{Id: 2},
	}, nil)
	artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(602), int64(1)).Return(domain.Article{
		Id:     602,
		Status: domain.ArticleStatusPublished,
		Author: domain.Author{Id: 2},
	}, nil)

	hdl := NewAuthorTagHandler(tagCli, nil, artSvc, nil, nil, logger.NopLogger{})
	server := gin.New()
	server.Use(func(ctx *gin.Context) {
		ctx.Set("users", ijwt.UserClaims{Id: 1})
	})
	hdl.RegisterRoutes(server)

	// 1. 伪造 author_id=2 读取他人草稿 601 的标签 -> 空数组
	req1, _ := http.NewRequest(http.MethodPost, "/tags/biz", bytes.NewBufferString(`{"biz":"article","biz_id":601,"author_id":2}`))
	req1.Header.Set("Content-Type", "application/json")
	resp1 := httptest.NewRecorder()
	server.ServeHTTP(resp1, req1)
	var body1 struct {
		Code int     `json:"code"`
		Data []TagVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp1.Body.Bytes(), &body1))
	assert.Empty(t, body1.Data)

	// 2. 已发布文章 602 正常返回标签
	req2, _ := http.NewRequest(http.MethodPost, "/tags/biz", bytes.NewBufferString(`{"biz":"ARTICLE","biz_id":602}`))
	req2.Header.Set("Content-Type", "application/json")
	resp2 := httptest.NewRecorder()
	server.ServeHTTP(resp2, req2)
	var body2 struct {
		Code int     `json:"code"`
		Data []TagVO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(resp2.Body.Bytes(), &body2))
	require.Len(t, body2.Data, 1)
	assert.Equal(t, int64(31), body2.Data[0].Id)

	// 3. AttachTags 拒绝白名单之外的 biz
	req3, _ := http.NewRequest(http.MethodPost, "/tags/attach", bytes.NewBufferString(`{"biz":"comment","biz_id":602,"tids":[31]}`))
	req3.Header.Set("Content-Type", "application/json")
	resp3 := httptest.NewRecorder()
	server.ServeHTTP(resp3, req3)
	var res3 Result
	require.NoError(t, json.Unmarshal(resp3.Body.Bytes(), &res3))
	assert.Equal(t, 4, res3.Code)
}
