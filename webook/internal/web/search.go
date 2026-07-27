package web

import (
	"context"
	"time"

	searchv1 "github.com/webook-project/webook/webook/api/proto/gen/search/v1"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/gin-gonic/gin"
)

type SearchHandler struct {
	client searchv1.SearchServiceClient
}

func NewSearchHandler(client searchv1.SearchServiceClient) *SearchHandler {
	return &SearchHandler{client: client}
}

func (h *SearchHandler) RegisterRoutes(server *gin.Engine) {
	g := server.Group("/search")
	g.POST("", ginx.WrapBodyAndToken[SearchReq, ijwt.UserClaims](h.Search))
}

type SearchReq struct {
	Expression string `json:"expression"`
}

type SearchArticleVO struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (h *SearchHandler) Search(ctx *gin.Context, req SearchReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.client == nil {
		return ginx.Result{Code: 5, Msg: "搜索服务不可用"}, nil
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resp, err := h.client.Search(rpcCtx, &searchv1.SearchRequest{
		Expression: req.Expression,
		Uid:        uc.Id,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "搜索服务调用失败"}, err
	}
	arts := resp.GetArticle().GetArticles()
	data := make([]SearchArticleVO, 0, len(arts))
	for _, art := range arts {
		data = append(data, SearchArticleVO{
			ID:      art.GetId(),
			Title:   art.GetTitle(),
			Content: art.GetContent(),
		})
	}
	return ginx.Result{Data: data}, nil
}

