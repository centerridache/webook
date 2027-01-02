package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
)

type ctxTraceKey struct{}

type stubCommentServiceClient struct {
	mu           sync.Mutex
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
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastCtx = ctx
	return &commentv1.DeleteCommentResponse{}, s.err
}

func (s *stubCommentServiceClient) CreateComment(ctx context.Context, in *commentv1.CreateCommentRequest, _ ...grpc.CallOption) (*commentv1.CreateCommentResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createCalls++
	s.lastCtx = ctx
	s.lastCreateReq = in
	return &commentv1.CreateCommentResponse{}, s.err
}

func (s *stubCommentServiceClient) GetMoreReplies(ctx context.Context, in *commentv1.GetMoreRepliesRequest, _ ...grpc.CallOption) (*commentv1.GetMoreRepliesResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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

type recordedCommentEvent struct {
	commenter   int64
	recipientID int64
	aid         int64
	title       string
	snippet     string
	isReply     bool
}

type spyCommentFeedProducer struct {
	mu     sync.Mutex
	events []recordedCommentEvent
}

func (s *spyCommentFeedProducer) ProduceArticlePublished(context.Context, int64, int64, string) error {
	return nil
}
func (s *spyCommentFeedProducer) ProduceArticleLiked(context.Context, int64, int64, int64, string) error {
	return nil
}
func (s *spyCommentFeedProducer) ProduceUserFollowed(context.Context, int64, int64) error {
	return nil
}
func (s *spyCommentFeedProducer) ProduceArticleCommented(_ context.Context, commenter, recipientId, aid int64, title, snippet string, isReply bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, recordedCommentEvent{
		commenter:   commenter,
		recipientID: recipientId,
		aid:         aid,
		title:       title,
		snippet:     snippet,
		isReply:     isReply,
	})
	return nil
}

func (s *spyCommentFeedProducer) snapshot() []recordedCommentEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]recordedCommentEvent, len(s.events))
	copy(out, s.events)
	return out
}

func TestCommentHandler_Create_Notifications(t *testing.T) {
	prev := moderationCfgSnapshot.Load()
	t.Cleanup(func() { moderationCfgSnapshot.Store(prev) })
	cfg := defaultModerationConfig()
	moderationCfgSnapshot.Store(&cfg)

	t.Run("top-level comment notifies article author", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := &stubCommentServiceClient{}
		artSvc := svcmocks.NewMockArticleService(ctrl)
		artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(20)).Return(domain.Article{
			Id:     88,
			Title:  "Go 并发编程指南",
			Author: domain.Author{Id: 10},
		}, nil)
		producer := &spyCommentFeedProducer{}

		h := NewCommentHandler(client, nil)
		h.SetNotificationDeps(artSvc, producer)

		res, err := h.Create(newTestGinContextWithTrace("trace-top"), CreateCommentReq{
			Biz:     "article",
			BizID:   88,
			Content: "写得非常清晰！",
		}, ijwt.UserClaims{Id: 20})
		require.NoError(t, err)
		assert.Equal(t, 0, res.Code)

		require.Eventually(t, func() bool {
			return len(producer.snapshot()) == 1
		}, time.Second, 10*time.Millisecond)

		evts := producer.snapshot()
		assert.Equal(t, recordedCommentEvent{
			commenter:   20,
			recipientID: 10,
			aid:         88,
			title:       "Go 并发编程指南",
			snippet:     "写得非常清晰！",
			isReply:     false,
		}, evts[0])
	})

	t.Run("reply to top-level comment notifies parent author and distinct article author", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := &stubCommentServiceClient{
			listResp: &commentv1.CommentListResponse{
				Comments: []*commentv1.Comment{
					{Id: 500, Uid: 30},
				},
			},
		}
		artSvc := svcmocks.NewMockArticleService(ctrl)
		artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(40)).Return(domain.Article{
			Id:     88,
			Title:  "Go 并发编程指南",
			Author: domain.Author{Id: 10},
		}, nil)
		producer := &spyCommentFeedProducer{}

		h := NewCommentHandler(client, nil)
		h.SetNotificationDeps(artSvc, producer)

		res, err := h.Create(newTestGinContextWithTrace("trace-reply-top"), CreateCommentReq{
			Biz:             "article",
			BizID:           88,
			Content:         "完全同意你的观点",
			RootCommentID:   500,
			ParentCommentID: 500,
		}, ijwt.UserClaims{Id: 40})
		require.NoError(t, err)
		assert.Equal(t, 0, res.Code)

		require.Eventually(t, func() bool {
			return len(producer.snapshot()) == 2
		}, time.Second, 10*time.Millisecond)

		evts := producer.snapshot()
		assert.Equal(t, recordedCommentEvent{
			commenter:   40,
			recipientID: 30,
			aid:         88,
			title:       "Go 并发编程指南",
			snippet:     "完全同意你的观点",
			isReply:     true,
		}, evts[0])
		assert.Equal(t, recordedCommentEvent{
			commenter:   40,
			recipientID: 10,
			aid:         88,
			title:       "Go 并发编程指南",
			snippet:     "完全同意你的观点",
			isReply:     false,
		}, evts[1])

		client.mu.Lock()
		require.NotNil(t, client.lastListReq)
		assert.Equal(t, int64(501), client.lastListReq.GetMinId())
		client.mu.Unlock()
	})

	t.Run("nested reply deduplicates when parent author is article author", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := &stubCommentServiceClient{
			repliesResp: &commentv1.GetMoreRepliesResponse{
				Replies: []*commentv1.Comment{
					{Id: 505, Uid: 10},
				},
			},
		}
		artSvc := svcmocks.NewMockArticleService(ctrl)
		artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(40)).Return(domain.Article{
			Id:     88,
			Title:  "Go 并发编程指南",
			Author: domain.Author{Id: 10},
		}, nil)
		producer := &spyCommentFeedProducer{}

		h := NewCommentHandler(client, nil)
		h.SetNotificationDeps(artSvc, producer)

		res, err := h.Create(newTestGinContextWithTrace("trace-nested"), CreateCommentReq{
			Biz:             "article",
			BizID:           88,
			Content:         "谢谢作者解答",
			RootCommentID:   500,
			ParentCommentID: 505,
		}, ijwt.UserClaims{Id: 40})
		require.NoError(t, err)
		assert.Equal(t, 0, res.Code)

		require.Eventually(t, func() bool {
			return len(producer.snapshot()) == 1
		}, time.Second, 10*time.Millisecond)
		// Ensure no duplicate second notification arrives
		time.Sleep(50 * time.Millisecond)

		evts := producer.snapshot()
		require.Len(t, evts, 1)
		assert.Equal(t, int64(10), evts[0].recipientID)
		assert.True(t, evts[0].isReply)

		client.mu.Lock()
		require.NotNil(t, client.lastRepliesReq)
		assert.Equal(t, int64(500), client.lastRepliesReq.GetRid())
		assert.Equal(t, int64(504), client.lastRepliesReq.GetMaxId())
		client.mu.Unlock()
	})

	t.Run("self-comment and self-reply send zero notifications", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		doneCh := make(chan struct{}, 2)
		client := &stubCommentServiceClient{
			listResp: &commentv1.CommentListResponse{
				Comments: []*commentv1.Comment{
					{Id: 600, Uid: 10},
				},
			},
		}
		artSvc := svcmocks.NewMockArticleService(ctrl)
		artSvc.EXPECT().GetPublishedById(gomock.Any(), int64(88), int64(10)).DoAndReturn(
			func(context.Context, int64, int64) (domain.Article, error) {
				doneCh <- struct{}{}
				return domain.Article{Id: 88, Title: "作者自己的文章", Author: domain.Author{Id: 10}}, nil
			},
		).Times(2)
		producer := &spyCommentFeedProducer{}

		h := NewCommentHandler(client, nil)
		h.SetNotificationDeps(artSvc, producer)

		// Self top-level comment
		_, err := h.Create(newTestGinContextWithTrace("trace-self-1"), CreateCommentReq{
			Biz:     "article",
			BizID:   88,
			Content: "补充一下背景",
		}, ijwt.UserClaims{Id: 10})
		require.NoError(t, err)

		// Self reply to own comment on own article
		_, err = h.Create(newTestGinContextWithTrace("trace-self-2"), CreateCommentReq{
			Biz:             "article",
			BizID:           88,
			Content:         "再补充一点",
			RootCommentID:   600,
			ParentCommentID: 600,
		}, ijwt.UserClaims{Id: 10})
		require.NoError(t, err)

		for i := 0; i < 2; i++ {
			select {
			case <-doneCh:
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for async notification lookup")
			}
		}
		time.Sleep(50 * time.Millisecond)
		assert.Empty(t, producer.snapshot())
	})
}
