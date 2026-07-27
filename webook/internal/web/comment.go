package web

import (
	"context"
	"strconv"
	"time"

	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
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

type CommentHandler struct {
	client  commentv1.CommentServiceClient
	userSvc service.UserService
}

func NewCommentHandler(client commentv1.CommentServiceClient, userSvc service.UserService) *CommentHandler {
	return &CommentHandler{client: client, userSvc: userSvc}
}

func (h *CommentHandler) RegisterRoutes(server *gin.Engine) {
	g := server.Group("/comments")
	g.POST("/list", ginx.WrapBodyAndToken[CommentListReq, ijwt.UserClaims](h.List))
	g.POST("/replies", ginx.WrapBodyAndToken[CommentRepliesReq, ijwt.UserClaims](h.Replies))
	g.POST("/create", ginx.WrapBodyAndToken[CreateCommentReq, ijwt.UserClaims](h.Create))
	g.POST("/delete", ginx.WrapBodyAndToken[DeleteCommentReq, ijwt.UserClaims](h.Delete))
}

func (h *CommentHandler) List(ctx *gin.Context, req CommentListReq, _ ijwt.UserClaims) (ginx.Result, error) {
	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resp, err := h.client.GetCommentList(rpcCtx, &commentv1.CommentListRequest{
		Biz:   req.Biz,
		Bizid: req.BizID,
		MinId: req.MinID,
		Limit: req.Limit,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	data := convertCommentList(resp.GetComments())
	h.fillNicknames(ctx, data)
	return ginx.Result{Data: data}, nil
}

func (h *CommentHandler) Replies(ctx *gin.Context, req CommentRepliesReq, _ ijwt.UserClaims) (ginx.Result, error) {
	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resp, err := h.client.GetMoreReplies(rpcCtx, &commentv1.GetMoreRepliesRequest{
		Rid:   req.Rid,
		MaxId: req.MaxID,
		Limit: req.Limit,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "评论服务暂不可用"}, err
	}
	data := convertCommentList(resp.GetReplies())
	h.fillNicknames(ctx, data)
	return ginx.Result{Data: data}, nil
}

func (h *CommentHandler) Create(ctx *gin.Context, req CreateCommentReq, uc ijwt.UserClaims) (ginx.Result, error) {
	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	comment := &commentv1.Comment{
		Uid:     uc.Id,
		Biz:     req.Biz,
		Bizid:   req.BizID,
		Content: req.Content,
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
	return ginx.Result{Msg: "OK"}, nil
}

func (h *CommentHandler) Delete(ctx *gin.Context, req DeleteCommentReq, uc ijwt.UserClaims) (ginx.Result, error) {
	base := ctx.Request.Context()
	rpcCtx := metadata.AppendToOutgoingContext(base, "x-operator-uid", strconv.FormatInt(uc.Id, 10))
	rpcCtx, cancel := context.WithTimeout(rpcCtx, 3*time.Second)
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
	if h.userSvc == nil {
		return
	}
	uidSet := make(map[int64]struct{}, len(comments))
	collectUIDs(comments, uidSet)
	if len(uidSet) == 0 {
		return
	}
	nicknames := make(map[int64]string, len(uidSet))
	for uid := range uidSet {
		if uid <= 0 {
			continue
		}
		u, err := h.userSvc.Profile(ctx, uid)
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
		if comments[i].UID > 0 {
			set[comments[i].UID] = struct{}{}
		}
		if comments[i].RootComment != nil {
			collectCommentUID(comments[i].RootComment, set)
		}
		if comments[i].ParentComment != nil {
			collectCommentUID(comments[i].ParentComment, set)
		}
		for j := range comments[i].Replies {
			collectUIDs(comments[i].Replies[j:j+1], set)
		}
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

