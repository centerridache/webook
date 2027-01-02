package web

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	feedv1 "github.com/webook-project/webook/webook/api/proto/gen/feed/v1"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/timex"
)

// FeedHandler 聚合 feed 微服务（推拉结合动态流）、文章详情、互动计数与用户昵称。
type FeedHandler struct {
	feedClient  feedv1.FeedSvcClient
	followSvc   followv1.FollowServiceClient
	artSvc      service.ArticleService
	userSvc     service.UserService
	intrSvc     intrv1.InteractiveServiceClient
	unreadStore cache.NoticeUnreadStore
	l           logger.LoggerV1
}

func NewFeedHandler(
	feedClient feedv1.FeedSvcClient,
	followSvc followv1.FollowServiceClient,
	artSvc service.ArticleService,
	userSvc service.UserService,
	intrSvc intrv1.InteractiveServiceClient,
	l logger.LoggerV1,
) *FeedHandler {
	return &FeedHandler{
		feedClient: feedClient,
		followSvc:  followSvc,
		artSvc:     artSvc,
		userSvc:    userSvc,
		intrSvc:    intrSvc,
		l:          l,
	}
}

func (h *FeedHandler) SetUnreadStore(store cache.NoticeUnreadStore) {
	h.unreadStore = store
}

func (h *FeedHandler) RegisterRoutes(server *gin.Engine) {
	g := server.Group("/feed")
	g.POST("/list", ginx.WrapBodyAndToken[FeedListReq, ijwt.UserClaims](h.List))
	g.GET("/unread", ginx.WrapToken[ijwt.UserClaims](h.Unread))
	g.POST("/read", ginx.WrapToken[ijwt.UserClaims](h.MarkRead))
}

type FeedUnreadResp struct {
	UnreadCount int64 `json:"unread_count"`
}

func (h *FeedHandler) Unread(ctx *gin.Context, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.unreadStore == nil {
		return ginx.Result{Code: 0, Msg: "OK", Data: FeedUnreadResp{UnreadCount: 0}}, nil
	}
	reqCtx := context.Background()
	if ctx != nil && ctx.Request != nil {
		reqCtx = ctx.Request.Context()
	}
	rpcCtx, cancel := context.WithTimeout(reqCtx, 2*time.Second)
	defer cancel()
	cnt, err := h.unreadStore.Get(rpcCtx, uc.Id)
	if err != nil {
		if h.l != nil {
			h.l.Error("获取未读通知数失败", logger.Int64("uid", uc.Id), logger.Error(err))
		}
		return ginx.Result{Code: 0, Msg: "OK", Data: FeedUnreadResp{UnreadCount: 0}}, nil
	}
	return ginx.Result{
		Code: 0,
		Msg:  "OK",
		Data: FeedUnreadResp{UnreadCount: cnt},
	}, nil
}

func (h *FeedHandler) MarkRead(ctx *gin.Context, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.unreadStore == nil {
		return ginx.Result{Code: 0, Msg: "OK"}, nil
	}
	reqCtx := context.Background()
	if ctx != nil && ctx.Request != nil {
		reqCtx = ctx.Request.Context()
	}
	rpcCtx, cancel := context.WithTimeout(reqCtx, 2*time.Second)
	defer cancel()
	if err := h.unreadStore.Clear(rpcCtx, uc.Id); err != nil {
		return ginx.Result{Code: 5, Msg: "清空未读通知数失败"}, err
	}
	return ginx.Result{Code: 0, Msg: "OK"}, nil
}

type FeedListReq struct {
	// Timestamp 游标时间戳（Unix 秒）；传 0 时默认取当前时间之后的最新动态
	Timestamp int64 `json:"timestamp"`
	Limit     int64 `json:"limit"`
	// Filter 可选过滤："all"（默认全部）| "article"（仅关注作者发文）| "notice"（仅收到的点赞/新粉丝/评论回复互动）
	Filter string `json:"filter"`
}

type FeedListResp struct {
	Items         []FeedItemVO `json:"items"`
	NextTimestamp int64        `json:"next_timestamp"`
	HasMore       bool         `json:"has_more"`
	FolloweeCount int64        `json:"followee_count"`
}

type FeedItemVO struct {
	ID             int64  `json:"id"`
	Type           string `json:"type"` // article_event | like_event | follow_event | comment_event
	Ctime          string `json:"ctime"`
	Timestamp      int64  `json:"timestamp"`
	ActorID        int64  `json:"actor_id"`
	ActorName      string `json:"actor_name"`
	ArticleID      int64  `json:"article_id,omitempty"`
	ArticleTitle   string `json:"article_title,omitempty"`
	ArticleBrief   string `json:"article_brief,omitempty"`
	CommentSnippet string `json:"comment_snippet,omitempty"`
	IsReply        bool   `json:"is_reply,omitempty"`
	ReadCnt        int64  `json:"read_cnt,omitempty"`
	LikeCnt        int64  `json:"like_cnt,omitempty"`
	CollectCnt     int64  `json:"collect_cnt,omitempty"`
}

func (h *FeedHandler) List(ctx *gin.Context, req FeedListReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.feedClient == nil {
		return ginx.Result{Code: 5, Msg: "动态流服务暂不可用"}, nil
	}
	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	cursor := req.Timestamp
	if cursor <= 0 {
		cursor = time.Now().Unix() + 2
	}
	filter := strings.ToLower(strings.TrimSpace(req.Filter))

	reqCtx := ctx.Request.Context()
	rpcCtx, cancel := context.WithTimeout(reqCtx, 4*time.Second)
	defer cancel()

	// 若带分类过滤则适当多拉取一些事件以便在网关侧过滤后仍能凑够一页
	fetchLimit := limit
	if filter == "article" || filter == "notice" {
		fetchLimit = limit * 2
	}

	resp, err := h.feedClient.FindFeedEvents(rpcCtx, &feedv1.FindFeedEventsRequest{
		Uid:       uc.Id,
		Limit:     fetchLimit,
		Timestamp: cursor,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "加载动态流失败"}, err
	}

	// 查询当前用户关注人数，方便前端区分「尚未关注任何人」与「关注的人暂未发新动态」
	var followeeCnt int64
	if h.followSvc != nil {
		if stResp, sErr := h.followSvc.GetFollowStatic(rpcCtx, &followv1.GetFollowStaticRequest{
			Followee: uc.Id,
		}); sErr == nil && stResp.GetFollowStatic() != nil {
			followeeCnt = stResp.GetFollowStatic().GetFollowees()
		}
	}

	rawEvents := resp.GetFeedEvents()
	if len(rawEvents) == 0 {
		return ginx.Result{
			Data: FeedListResp{
				Items:         []FeedItemVO{},
				NextTimestamp: 0,
				HasMore:       false,
				FolloweeCount: followeeCnt,
			},
		}, nil
	}

	type parsedEvt struct {
		raw            *feedv1.FeedEvent
		actorID        int64
		articleID      int64
		extTitle       string
		commentSnippet string
		isReply        bool
	}

	parsed := make([]parsedEvt, 0, len(rawEvents))
	uidSet := make(map[int64]struct{})
	aidSet := make(map[int64]struct{})

	for _, ev := range rawEvents {
		typ := ev.GetType()
		if filter == "article" && typ != "article_event" {
			continue
		}
		if filter == "notice" && typ != "like_event" && typ != "follow_event" && typ != "comment_event" {
			continue
		}
		ext := make(map[string]string)
		_ = json.Unmarshal([]byte(ev.GetContent()), &ext)

		var actorID, articleID int64
		var commentSnippet string
		var isReply bool
		switch typ {
		case "article_event":
			actorID, _ = strconv.ParseInt(ext["uid"], 10, 64)
			articleID, _ = strconv.ParseInt(ext["aid"], 10, 64)
		case "like_event":
			actorID, _ = strconv.ParseInt(ext["liker"], 10, 64)
			articleID, _ = strconv.ParseInt(ext["bizId"], 10, 64)
		case "follow_event":
			actorID, _ = strconv.ParseInt(ext["follower"], 10, 64)
		case "comment_event":
			actorID, _ = strconv.ParseInt(ext["commenter"], 10, 64)
			articleID, _ = strconv.ParseInt(ext["bizId"], 10, 64)
			commentSnippet = ext["snippet"]
			isReply = strings.EqualFold(strings.TrimSpace(ext["is_reply"]), "true")
		default:
			continue
		}

		if actorID > 0 {
			uidSet[actorID] = struct{}{}
		}
		if articleID > 0 {
			aidSet[articleID] = struct{}{}
		}
		parsed = append(parsed, parsedEvt{
			raw:            ev,
			actorID:        actorID,
			articleID:      articleID,
			extTitle:       ext["title"],
			commentSnippet: commentSnippet,
			isReply:        isReply,
		})
		if int64(len(parsed)) >= limit {
			break
		}
	}

	// 批量补齐用户昵称
	nickMap := make(map[int64]string, len(uidSet))
	if h.userSvc != nil {
		for uid := range uidSet {
			if u, uErr := h.userSvc.Profile(reqCtx, uid); uErr == nil {
				name := strings.TrimSpace(u.Nickname)
				if name == "" {
					name = fmt.Sprintf("用户 #%d", uid)
				}
				nickMap[uid] = name
			}
		}
	}

	// 批量补齐已发布文章标题与摘要（读取线上发布表，确保未发布草稿/已撤回文章不会泄漏）
	artMap := make(map[int64]domain.Article, len(aidSet))
	validAids := make([]int64, 0, len(aidSet))
	if h.artSvc != nil {
		for aid := range aidSet {
			if art, aErr := h.artSvc.GetPublishedById(rpcCtx, aid, 0); aErr == nil && art.Id > 0 && art.Status == domain.ArticleStatusPublished {
				artMap[aid] = art
				validAids = append(validAids, aid)
			}
		}
	}

	// 批量补齐互动指标
	intrMap := make(map[int64]*intrv1.Interactive, len(validAids))
	if h.intrSvc != nil && len(validAids) > 0 {
		if iResp, iErr := h.intrSvc.GetByIds(rpcCtx, &intrv1.GetByIdsRequest{
			Biz: "article",
			Ids: validAids,
		}); iErr == nil && iResp != nil {
			intrMap = iResp.GetIntrs()
		}
	}

	items := make([]FeedItemVO, 0, len(parsed))
	var minTs int64
	for _, pe := range parsed {
		ts := pe.raw.GetCtime()
		if minTs == 0 || (ts > 0 && ts < minTs) {
			minTs = ts
		}

		actorName := nickMap[pe.actorID]
		if actorName == "" && pe.actorID > 0 {
			actorName = fmt.Sprintf("用户 #%d", pe.actorID)
		}

		vo := FeedItemVO{
			ID:             pe.raw.GetId(),
			Type:           pe.raw.GetType(),
			Timestamp:      ts,
			Ctime:          timex.FormatAPIDateTime(time.Unix(ts, 0)),
			ActorID:        pe.actorID,
			ActorName:      actorName,
			ArticleID:      pe.articleID,
			CommentSnippet: pe.commentSnippet,
			IsReply:        pe.isReply,
		}

		if pe.articleID > 0 {
			art, ok := artMap[pe.articleID]
			if !ok || art.Status != domain.ArticleStatusPublished {
				// 已撤回或未发布的文章在动态流中一律隐藏，避免泄漏草稿/下架内容
				if pe.raw.GetType() == "article_event" || h.artSvc != nil {
					continue
				}
			}
			if ok {
				vo.ArticleTitle = art.Title
				vo.ArticleBrief = art.Abstract()
				if vo.ActorName == "" && art.Author.Name != "" {
					vo.ActorName = art.Author.Name
				}
			} else if pe.extTitle != "" {
				vo.ArticleTitle = pe.extTitle
			}
			if intr := intrMap[pe.articleID]; intr != nil {
				vo.ReadCnt = intr.GetReadCnt()
				vo.LikeCnt = intr.GetLikeCnt()
				vo.CollectCnt = intr.GetCollectCnt()
			}
		}
		items = append(items, vo)
	}

	hasMore := int64(len(rawEvents)) >= fetchLimit && minTs > 0
	return ginx.Result{
		Data: FeedListResp{
			Items:         items,
			NextTimestamp: minTs,
			HasMore:       hasMore,
			FolloweeCount: followeeCnt,
		},
	}, nil
}
