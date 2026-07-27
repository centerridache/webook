package web

import (
	"net/http"

	"github.com/webook-project/webook/webook/internal/repository/dao"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AiNewsDigestHandler 返回最近一次定时任务写入的速递条目（无需登录）。
type AiNewsDigestHandler struct {
	db *gorm.DB
}

func NewAiNewsDigestHandler(db *gorm.DB) *AiNewsDigestHandler {
	return &AiNewsDigestHandler{db: db}
}

func (h *AiNewsDigestHandler) RegisterRoutes(server *gin.Engine) {
	server.GET("/digest/ai-news", h.Latest)
}

type aiNewsDigestDTO struct {
	BatchID int64              `json:"batch_id"`
	Items   []aiNewsDigestItem `json:"items"`
}

type aiNewsDigestItem struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Summary string `json:"summary"`
	Score   int    `json:"score"`
	HNID    int64  `json:"hn_id"`
}

func (h *AiNewsDigestHandler) Latest(ctx *gin.Context) {
	empty := aiNewsDigestDTO{Items: []aiNewsDigestItem{}}
	if h.db == nil {
		ctx.JSON(http.StatusOK, Result{Data: empty})
		return
	}
	var batchID int64
	err := h.db.WithContext(ctx).Model(&dao.AINewsDigestItem{}).
		Select("COALESCE(MAX(batch_id), 0)").Scan(&batchID).Error
	if err != nil || batchID == 0 {
		ctx.JSON(http.StatusOK, Result{Data: empty})
		return
	}
	var rows []dao.AINewsDigestItem
	if err := h.db.WithContext(ctx).Where("batch_id = ?", batchID).
		Order("sort_order ASC").Find(&rows).Error; err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "读取失败"})
		return
	}
	out := make([]aiNewsDigestItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, aiNewsDigestItem{
			Title:   r.Title,
			URL:     r.URL,
			Summary: r.Summary,
			Score:   r.Score,
			HNID:    r.HNID,
		})
	}
	ctx.JSON(http.StatusOK, Result{Data: aiNewsDigestDTO{BatchID: batchID, Items: out}})
}
