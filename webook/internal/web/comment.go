package web

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	feedevt "github.com/webook-project/webook/webook/internal/events/feed"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/timex"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	defaultCommentLimit = 20
	maxCommentLimit     = 100
	maxCommentRunes     = 500
	commentRPCTimeout   = 3 * time.Second
)

func clampCommentLimit(limit int64) int64 {
	if limit <= 0 {
		return defaultCommentLimit
	}
	if limit > maxCommentLimit {
		return maxCommentLimit
	}
	return limit
}

func commentRequestContext(ctx *gin.Context) context.Context {
	if ctx != nil && ctx.Request != nil {
		return ctx.Request.Context()
	}
	return context.Background()
}

type CommentHandler struct {
	client       commentv1.CommentServiceClient
	userSvc      service.UserService
	artSvc       service.ArticleService
	feedProducer feedevt.Producer
}

func NewCommentHandler(client commentv1.CommentServiceClient, userSvc service.UserService) *CommentHandler {
	return &CommentHandler{client: client, userSvc: userSvc}
}

func (h *CommentHandler) SetNotificationDeps(artSvc service.ArticleService, producer feedevt.Producer) {
	h.artSvc = artSvc
	h.feedProducer = producer
}

func (h *CommentHandler) RegisterRoutes(server *gin.Engine) {
	g := server.Group("/comments")
	g.POST("/list", ginx.WrapBodyV1[CommentListReq](h.List))
	g.POST("/replies", ginx.WrapBodyV1[CommentRepliesReq](h.Replies))
	g.POST("/create", ginx.WrapBodyAndToken[CreateCommentReq, ijwt.UserClaims](h.Create))
	g.POST("/delete", ginx.WrapBodyAndToken[DeleteCommentReq, ijwt.UserClaims](h.Delete))
}

func (h *CommentHandler) List(ctx *gin.Context, req CommentListReq) (ginx.Result, error) {
	baseCtx := commentRequestContext(ctx)
	rpcCtx, cancel := context.WithTimeout(baseCtx, commentRPCTimeout)
	defer cancel()
	resp, err := h.client.GetCommentList(rpcCtx, &commentv1.CommentListRequest{
		Biz:   req.Biz,
		Bizid: req.BizID,
		MinId: req.MinID,
		Limit: clampCommentLimit(req.Limit),
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	data := convertCommentList(resp.GetComments())
	h.fillNicknames(baseCtx, data)
	return ginx.Result{Data: data}, nil
}

func (h *CommentHandler) Replies(ctx *gin.Context, req CommentRepliesReq) (ginx.Result, error) {
	baseCtx := commentRequestContext(ctx)
	rpcCtx, cancel := context.WithTimeout(baseCtx, commentRPCTimeout)
	defer cancel()
	resp, err := h.client.GetMoreReplies(rpcCtx, &commentv1.GetMoreRepliesRequest{
		Rid:   req.Rid,
		MaxId: req.MaxID,
		Limit: clampCommentLimit(req.Limit),
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	data := convertCommentList(resp.GetReplies())
	h.fillNicknames(baseCtx, data)
	return ginx.Result{Data: data}, nil
}

func (h *CommentHandler) Create(ctx *gin.Context, req CreateCommentReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if req.BizID <= 0 {
		return ginx.Result{Code: 4, Msg: "参数错误"}, nil
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return ginx.Result{Code: 4, Msg: "评论内容不能为空"}, nil
	}
	if utf8.RuneCountInString(content) > maxCommentRunes {
		return ginx.Result{Code: 4, Msg: "评论内容不能超过500字"}, nil
	}
	if combo := hitRiskCombo(content, builtInStrictRiskCombos); combo != "" {
		return ginx.Result{Code: 4, Msg: fmt.Sprintf("评论内容命中高风险组合词：%s", combo)}, nil
	}
	if hit := hitBlockedWords(content, getModerationConfig().BlockWords); hit != "" {
		return ginx.Result{Code: 4, Msg: fmt.Sprintf("评论内容包含敏感词：%s", hit)}, nil
	}

	baseCtx := commentRequestContext(ctx)
	rpcCtx, cancel := context.WithTimeout(baseCtx, commentRPCTimeout)
	defer cancel()
	comment := &commentv1.Comment{
		Uid:     uc.Id,
		Biz:     req.Biz,
		Bizid:   req.BizID,
		Content: content,
	}
	if req.RootCommentID > 0 {
		comment.RootComment = &commentv1.Comment{Id: req.RootCommentID}
	}
	if req.ParentCommentID > 0 {
		comment.ParentComment = &commentv1.Comment{Id: req.ParentCommentID}
	}
	_, err := h.client.CreateComment(rpcCtx, &commentv1.CreateCommentRequest{Comment: comment})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	if strings.EqualFold(strings.TrimSpace(req.Biz), "article") && h.feedProducer != nil {
		notifyBaseCtx := context.WithoutCancel(baseCtx)
		commenter := uc.Id
		biz := req.Biz
		bizID := req.BizID
		rootID := req.RootCommentID
		parentID := req.ParentCommentID
		snippet := content
		go h.notifyArticleComment(notifyBaseCtx, commenter, biz, bizID, rootID, parentID, snippet)
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (h *CommentHandler) notifyArticleComment(
	baseCtx context.Context,
	commenter int64,
	biz string,
	articleID int64,
	rootCommentID int64,
	parentCommentID int64,
	snippet string,
) {
	notifyCtx, cancel := context.WithTimeout(baseCtx, commentRPCTimeout)
	defer cancel()

	var articleAuthorID int64
	var articleTitle string
	if h.artSvc != nil {
		if art, err := h.artSvc.GetPublishedById(notifyCtx, articleID, commenter); err == nil {
			articleAuthorID = art.Author.Id
			articleTitle = art.Title
		}
	}

	var parentUID int64
	if parentCommentID > 0 {
		parentUID = h.resolveParentCommentUID(notifyCtx, biz, articleID, rootCommentID, parentCommentID)
	}

	// 1. 若为回复评论，通知父评论作者（跳过自己）
	if parentUID > 0 && parentUID != commenter {
		_ = h.feedProducer.ProduceArticleCommented(notifyCtx, commenter, parentUID, articleID, articleTitle, snippet, true)
	}

	// 2. 通知文章作者（跳过自己，且避免与父评论作者重复推送）
	if articleAuthorID > 0 && articleAuthorID != commenter && articleAuthorID != parentUID {
		_ = h.feedProducer.ProduceArticleCommented(notifyCtx, commenter, articleAuthorID, articleID, articleTitle, snippet, false)
	}
}

func (h *CommentHandler) resolveParentCommentUID(
	ctx context.Context,
	biz string,
	bizID int64,
	rootCommentID int64,
	parentCommentID int64,
) int64 {
	if h.client == nil || parentCommentID <= 0 {
		return 0
	}
	if rootCommentID <= 0 || rootCommentID == parentCommentID {
		resp, err := h.client.GetCommentList(ctx, &commentv1.CommentListRequest{
			Biz:   biz,
			Bizid: bizID,
			MinId: parentCommentID + 1,
			Limit: 5,
		})
		if err != nil {
			return 0
		}
		for _, c := range resp.GetComments() {
			if c != nil && c.GetId() == parentCommentID {
				return c.GetUid()
			}
		}
		return 0
	}
	maxID := parentCommentID - 1
	if maxID < 0 {
		maxID = 0
	}
	resp, err := h.client.GetMoreReplies(ctx, &commentv1.GetMoreRepliesRequest{
		Rid:   rootCommentID,
		MaxId: maxID,
		Limit: 5,
	})
	if err != nil {
		return 0
	}
	for _, r := range resp.GetReplies() {
		if r != nil && r.GetId() == parentCommentID {
			return r.GetUid()
		}
	}
	return 0
}

func (h *CommentHandler) Delete(ctx *gin.Context, req DeleteCommentReq, uc ijwt.UserClaims) (ginx.Result, error) {
	base := commentRequestContext(ctx)
	rpcCtx := metadata.AppendToOutgoingContext(base, "x-operator-uid", strconv.FormatInt(uc.Id, 10))
	rpcCtx, cancel := context.WithTimeout(rpcCtx, commentRPCTimeout)
	defer cancel()
	_, err := h.client.DeleteComment(rpcCtx, &commentv1.DeleteCommentRequest{Id: req.ID})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.PermissionDenied:
				return ginx.Result{Code: 4, Msg: "无权删除该评论"}, nil
			case codes.NotFound:
				return ginx.Result{Code: 4, Msg: "评论不存在"}, nil
			case codes.Unauthenticated:
				return ginx.Result{Code: 4, Msg: "请先登录"}, nil
			}
		}
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	return ginx.Result{Msg: "OK"}, nil
}

type CommentListReq struct {
	Biz   string `json:"biz"`
	BizID int64  `json:"biz_id"`
	MinID int64  `json:"min_id"`
	Limit int64  `json:"limit"`
}

type CommentRepliesReq struct {
	Rid   int64 `json:"rid"`
	MaxID int64 `json:"max_id"`
	Limit int64 `json:"limit"`
}

type CreateCommentReq struct {
	Biz             string `json:"biz"`
	BizID           int64  `json:"biz_id"`
	Content         string `json:"content"`
	RootCommentID   int64  `json:"root_comment_id"`
	ParentCommentID int64  `json:"parent_comment_id"`
}

type DeleteCommentReq struct {
	ID int64 `json:"id"`
}

type CommentVO struct {
	ID            int64      `json:"id"`
	UID           int64      `json:"uid"`
	Nickname      string     `json:"nickname,omitempty"`
	Biz           string     `json:"biz"`
	BizID         int64      `json:"biz_id"`
	Content       string     `json:"content"`
	RootComment   *CommentVO `json:"root_comment,omitempty"`
	ParentComment *CommentVO `json:"parent_comment,omitempty"`
	Replies       []CommentVO `json:"replies,omitempty"`
	Ctime         string     `json:"ctime,omitempty"`
	Utime         string     `json:"utime,omitempty"`
}

func convertCommentList(src []*commentv1.Comment) []CommentVO {
	res := make([]CommentVO, 0, len(src))
	for _, c := range src {
		if c == nil {
			continue
		}
		res = append(res, convertComment(c))
	}
	return res
}

func convertComment(src *commentv1.Comment) CommentVO {
	vo := CommentVO{
		ID:      src.GetId(),
		UID:     src.GetUid(),
		Biz:     src.GetBiz(),
		BizID:   src.GetBizid(),
		Content: src.GetContent(),
		Ctime:   formatPBTime(src.GetCtime()),
		Utime:   formatPBTime(src.GetUtime()),
	}
	if src.GetRootComment() != nil {
		root := convertComment(src.GetRootComment())
		vo.RootComment = &root
	}
	if src.GetParentComment() != nil {
		parent := convertComment(src.GetParentComment())
		vo.ParentComment = &parent
	}
	for _, pr := range src.GetPreviewReplies() {
		if pr == nil {
			continue
		}
		vo.Replies = append(vo.Replies, convertComment(pr))
	}
	return vo
}

func formatPBTime(ts *timestamppb.Timestamp) string {
	if ts == nil {
		return ""
	}
	t := ts.AsTime()
	if t.IsZero() {
		return ""
	}
	return timex.FormatAPIDateTime(t)
}

func (h *CommentHandler) fillNicknames(ctx context.Context, comments []CommentVO) {
	if h.userSvc == nil || len(comments) == 0 {
		return
	}
	uidSet := make(map[int64]struct{}, len(comments))
	collectUIDs(comments, uidSet)
	if len(uidSet) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	profileCtx, cancel := context.WithTimeout(ctx, commentRPCTimeout)
	defer cancel()

	nicknames := make(map[int64]string, len(uidSet))
	for uid := range uidSet {
		if uid <= 0 || profileCtx.Err() != nil {
			continue
		}
		u, err := h.userSvc.Profile(profileCtx, uid)
		if err != nil || u.Nickname == "" {
			continue
		}
		nicknames[uid] = u.Nickname
	}
	for i := range comments {
		applyCommentNickname(&comments[i], nicknames)
	}
}

func collectUIDs(comments []CommentVO, set map[int64]struct{}) {
	for i := range comments {
		collectCommentUID(&comments[i], set)
	}
}

func collectCommentUID(comment *CommentVO, set map[int64]struct{}) {
	if comment == nil {
		return
	}
	if comment.UID > 0 {
		set[comment.UID] = struct{}{}
	}
	if comment.RootComment != nil {
		collectCommentUID(comment.RootComment, set)
	}
	if comment.ParentComment != nil {
		collectCommentUID(comment.ParentComment, set)
	}
	for i := range comment.Replies {
		collectCommentUID(&comment.Replies[i], set)
	}
}

func applyCommentNickname(comment *CommentVO, names map[int64]string) {
	if comment == nil {
		return
	}
	if name, ok := names[comment.UID]; ok {
		comment.Nickname = name
	}
	if comment.RootComment != nil {
		applyCommentNickname(comment.RootComment, names)
	}
	if comment.ParentComment != nil {
		applyCommentNickname(comment.ParentComment, names)
	}
	for i := range comment.Replies {
		applyCommentNickname(&comment.Replies[i], names)
	}
}

