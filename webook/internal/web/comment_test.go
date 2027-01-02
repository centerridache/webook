package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"google.golang.org/grpc"
)

type ctxTraceKey struct{}

type stubCommentServiceClient struct {
	listCalls    int
	repliesCalls int
	createCalls  int

	lastCtx        context.Context
	lastListReq    *commentv1.CommentListRequest
	lastRepliesReq *commentv1.GetMoreRepliesRequest
	lastCreateReq  *commentv1.CreateCommentRequest

	listResp    *commentv1.CommentListResponse
	repliesResp *commentv1.GetMoreRepliesResponse
	err         error
}

func (s *stubCommentServiceClient) GetCommentList(ctx context.Context, in *commentv1.CommentListRequest, _ ...grpc.CallOption) (*commentv1.CommentListResponse, error) {
	s.listCalls++
	s.lastCtx = ctx
	s.lastListReq = in
	if s.err != nil {
		return nil, s.err
	}
	if s.listResp != nil {
		return s.listResp, nil
	}
	return &commentv1.CommentListResponse{}, nil
}

func (s *stubCommentServiceClient) DeleteComment(ctx context.Context, _ *commentv1.DeleteCommentRequest, _ ...grpc.CallOption) (*commentv1.DeleteCommentResponse, error) {
	s.lastCtx = ctx
	return &commentv1.DeleteCommentResponse{}, s.err
}

func (s *stubCommentServiceClient) CreateComment(ctx context.Context, in *commentv1.CreateCommentRequest, _ ...grpc.CallOption) (*commentv1.CreateCommentResponse, error) {
	s.createCalls++
	s.lastCtx = ctx
	s.lastCreateReq = in
	return &commentv1.CreateCommentResponse{}, s.err
}

func (s *stubCommentServiceClient) GetMoreReplies(ctx context.Context, in *commentv1.GetMoreRepliesRequest, _ ...grpc.CallOption) (*commentv1.GetMoreRepliesResponse, error) {
	s.repliesCalls++
	s.lastCtx = ctx
	s.lastRepliesReq = in
	if s.err != nil {
		return nil, s.err
	}
	if s.repliesResp != nil {
		return s.repliesResp, nil
	}
	return &commentv1.GetMoreRepliesResponse{}, nil
}

type stubCommentUserService struct {
	mu          sync.Mutex
	profileCnt  map[int64]int
	profiles    map[int64]domain.User
	lastCtx     context.Context
	hasDeadline bool
}

func (s *stubCommentUserService) SignUp(context.Context, domain.User) error { return nil }
func (s *stubCommentUserService) Login(context.Context, string, string) (domain.User, error) {
	return domain.User{}, nil
}
func (s *stubCommentUserService) FindByEmail(context.Context, string) (domain.User, error) {
	return domain.User{}, nil
}
func (s *stubCommentUserService) Edit(context.Context, domain.User) error { return nil }
func (s *stubCommentUserService) FindOrCreate(context.Context, string) (domain.User, error) {
	return domain.User{}, nil
}
func (s *stubCommentUserService) FindOrCreateByWechat(context.Context, domain.WeChatInfo) (domain.User, error) {
	return domain.User{}, nil
}
func (s *stubCommentUserService) CompleteRegistration(context.Context, string, bool, string) (domain.User, error) {
	return domain.User{}, nil
}
func (s *stubCommentUserService) Profile(ctx context.Context, id int64) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.profileCnt == nil {
		s.profileCnt = make(map[int64]int)
	}
	s.profileCnt[id]++
	s.lastCtx = ctx
	_, s.hasDeadline = ctx.Deadline()
	return s.profiles[id], nil
}

func newTestGinContextWithTrace(traceVal string) *gin.Context {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/comments/test", nil)
	if traceVal != "" {
		req = req.WithContext(context.WithValue(req.Context(), ctxTraceKey{}, traceVal))
	}
	c.Request = req
	return c
}

func TestCommentHandler_Create_ValidationAndModeration(t *testing.T) {
	prev := moderationCfgSnapshot.Load()
	t.Cleanup(func() { moderationCfgSnapshot.Store(prev) })
	cfg := defaultModerationConfig()
	moderationCfgSnapshot.Store(&cfg)

	uc := ijwt.UserClaims{Id: 42}

	rejectCases := []struct {
		name string
		req  CreateCommentReq
	}{
		{
			name: "zero biz id",
			req:  CreateCommentReq{Biz: "article", BizID: 0, Content: "hello"},
		},
		{
			name: "negative biz id",
			req:  CreateCommentReq{Biz: "article", BizID: -10, Content: "hello"},
		},
		{
			name: "empty content",
			req:  CreateCommentReq{Biz: "article", BizID: 1, Content: ""},
		},
		{
			name: "whitespace only content",
			req:  CreateCommentReq{Biz: "article", BizID: 1, Content: "   \t\n  "},
		},
		{
			name: "over 500 runes",
			req:  CreateCommentReq{Biz: "article", BizID: 1, Content: strings.Repeat("评", 501)},
		},
		{
			name: "sensitive block word",
			req:  CreateCommentReq{Biz: "article", BizID: 1, Content: "这里有一个赌博平台推广"},
		},
		{
			name: "strict risk combo",
			req:  CreateCommentReq{Biz: "article", BizID: 1, Content: "请点击这个钓鱼链接并输入验证码"},
		},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &stubCommentServiceClient{}
			h := NewCommentHandler(client, nil)
			res, err := h.Create(newTestGinContextWithTrace("trace-1"), tc.req, uc)
			require.NoError(t, err)
			assert.Equal(t, 4, res.Code)
			assert.Equal(t, 0, client.createCalls, "rejected comment must not invoke RPC")
		})
	}

	t.Run("exact 500 runes succeeds and propagates request context with timeout", func(t *testing.T) {
		client := &stubCommentServiceClient{}
		h := NewCommentHandler(client, nil)
		content500 := strings.Repeat("好", 500)

		res, err := h.Create(newTestGinContextWithTrace("trace-ok"), CreateCommentReq{
			Biz:     "article",
			BizID:   88,
			Content: "  " + content500 + "  ",
		}, uc)
		require.NoError(t, err)
		assert.Equal(t, 0, res.Code)
		assert.Equal(t, "OK", res.Msg)
		require.Equal(t, 1, client.createCalls)
		assert.Equal(t, content500, client.lastCreateReq.GetComment().GetContent())
		assert.Equal(t, "trace-ok", client.lastCtx.Value(ctxTraceKey{}))
		_, hasDeadline := client.lastCtx.Deadline()
		assert.True(t, hasDeadline, "RPC context must carry timeout deadline")
	})
}

func TestCommentHandler_PaginationClamping(t *testing.T) {
	cases := []struct {
		name      string
		input     int64
		wantLimit int64
	}{
		{name: "zero defaults to 20", input: 0, wantLimit: 20},
		{name: "negative defaults to 20", input: -9, wantLimit: 20},
		{name: "within range preserved", input: 35, wantLimit: 35},
		{name: "above 100 clamped to 100", input: 500, wantLimit: 100},
	}

	for _, tc := range cases {
		t.Run("List/"+tc.name, func(t *testing.T) {
			client := &stubCommentServiceClient{}
			h := NewCommentHandler(client, nil)
			_, err := h.List(newTestGinContextWithTrace("trace-list"), CommentListReq{
				Biz:   "article",
				BizID: 1,
				Limit: tc.input,
			})
			require.NoError(t, err)
			require.Equal(t, 1, client.listCalls)
			assert.Equal(t, tc.wantLimit, client.lastListReq.GetLimit())
			assert.Equal(t, "trace-list", client.lastCtx.Value(ctxTraceKey{}))
			_, hasDeadline := client.lastCtx.Deadline()
			assert.True(t, hasDeadline)
		})

		t.Run("Replies/"+tc.name, func(t *testing.T) {
			client := &stubCommentServiceClient{}
			h := NewCommentHandler(client, nil)
			_, err := h.Replies(newTestGinContextWithTrace("trace-replies"), CommentRepliesReq{
				Rid:   10,
				Limit: tc.input,
			})
			require.NoError(t, err)
			require.Equal(t, 1, client.repliesCalls)
			assert.Equal(t, tc.wantLimit, client.lastRepliesReq.GetLimit())
			assert.Equal(t, "trace-replies", client.lastCtx.Value(ctxTraceKey{}))
			_, hasDeadline := client.lastCtx.Deadline()
			assert.True(t, hasDeadline)
		})
	}
}

func TestCommentHandler_FillNicknames_DeduplicatesUIDsAndPropagatesContext(t *testing.T) {
	client := &stubCommentServiceClient{
		listResp: &commentv1.CommentListResponse{
			Comments: []*commentv1.Comment{
				{
					Id:      1,
					Uid:     101,
					Content: "first",
					PreviewReplies: []*commentv1.Comment{
						{
							Id:            2,
							Uid:           102,
							Content:       "reply 1",
							ParentComment: &commentv1.Comment{Id: 1, Uid: 101},
						},
						{
							Id:      3,
							Uid:     101,
							Content: "reply 2 by same user",
						},
						{
							Id:      4,
							Uid:     0, // invalid uid must be skipped
							Content: "anon",
						},
					},
				},
				{
					Id:      5,
					Uid:     102,
					Content: "second comment by 102",
				},
				{
					Id:      6,
					Uid:     -5, // negative uid must be skipped
					Content: "negative uid",
				},
			},
		},
	}
	userSvc := &stubCommentUserService{
		profiles: map[int64]domain.User{
			101: {Id: 101, Nickname: "Alice"},
			102: {Id: 102, Nickname: "Bob"},
		},
	}

	h := NewCommentHandler(client, userSvc)
	res, err := h.List(newTestGinContextWithTrace("trace-nick"), CommentListReq{
		Biz:   "article",
		BizID: 7,
		Limit: 10,
	})
	require.NoError(t, err)

	comments, ok := res.Data.([]CommentVO)
	require.True(t, ok)
	require.Len(t, comments, 3)

	assert.Equal(t, "Alice", comments[0].Nickname)
	require.Len(t, comments[0].Replies, 3)
	assert.Equal(t, "Bob", comments[0].Replies[0].Nickname)
	require.NotNil(t, comments[0].Replies[0].ParentComment)
	assert.Equal(t, "Alice", comments[0].Replies[0].ParentComment.Nickname)
	assert.Equal(t, "Alice", comments[0].Replies[1].Nickname)
	assert.Equal(t, "", comments[0].Replies[2].Nickname)
	assert.Equal(t, "Bob", comments[1].Nickname)

	assert.Equal(t, map[int64]int{101: 1, 102: 1}, userSvc.profileCnt, "each unique positive UID must be queried strictly once")
	assert.Equal(t, "trace-nick", userSvc.lastCtx.Value(ctxTraceKey{}))
	assert.True(t, userSvc.hasDeadline, "Profile lookup context must carry timeout deadline")
}
