package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	tagv1 "github.com/webook-project/webook/webook/api/proto/gen/tag/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/timex"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/sync/errgroup"
)

var authorTagTracer = otel.Tracer("webook/internal/web/author_tag")

var _ handler = (*AuthorTagHandler)(nil)

// AuthorTagHandler 负责标签管理（tag 微服务接入）与创作者公开主页（作品集、粉丝统计、按标签筛选）。
type AuthorTagHandler struct {
	tagSvc    tagv1.TagServiceClient
	userSvc   service.UserService
	artSvc    service.ArticleService
	followSvc followv1.FollowServiceClient
	intrSvc   intrv1.InteractiveServiceClient
	l         logger.LoggerV1
}

func NewAuthorTagHandler(
	tagSvc tagv1.TagServiceClient,
	userSvc service.UserService,
	artSvc service.ArticleService,
	followSvc followv1.FollowServiceClient,
	intrSvc intrv1.InteractiveServiceClient,
	l logger.LoggerV1,
) *AuthorTagHandler {
	return &AuthorTagHandler{
		tagSvc:    tagSvc,
		userSvc:   userSvc,
		artSvc:    artSvc,
		followSvc: followSvc,
		intrSvc:   intrSvc,
		l:         l,
	}
}

func (h *AuthorTagHandler) RegisterRoutes(server *gin.Engine) {
	tg := server.Group("/tags")
	tg.GET("/list", ginx.WrapToken[ijwt.UserClaims](h.ListTags))
	tg.POST("/create", ginx.WrapBodyAndToken[CreateTagReq, ijwt.UserClaims](h.CreateTag))
	tg.POST("/attach", ginx.WrapBodyAndToken[AttachTagsReq, ijwt.UserClaims](h.AttachTags))
	tg.POST("/biz", h.GetBizTags)

	ag := server.Group("/authors")
	ag.GET("/profile", h.AuthorProfile)
	ag.POST("/articles", h.AuthorArticles)
}

type TagVO struct {
	Id   int64  `json:"id"`
	Name string `json:"name"`
	Uid  int64  `json:"uid,omitempty"`
}

type CreateTagReq struct {
	Name string `json:"name"`
}

type AttachTagsReq struct {
	Biz   string  `json:"biz"`
	BizId int64   `json:"biz_id"`
	Tids  []int64 `json:"tids"`
}

type GetBizTagsReq struct {
	Biz      string `json:"biz"`
	BizId    int64  `json:"biz_id"`
	AuthorId int64  `json:"author_id"`
}

type AuthorProfileVO struct {
	Id             int64   `json:"id"`
	Nickname       string  `json:"nickname"`
	AboutMe        string  `json:"about_me"`
	Ctime          string  `json:"ctime"`
	Followers      int64   `json:"followers"`
	Followees      int64   `json:"followees"`
	Followed       bool    `json:"followed"`
	IsSelf         bool    `json:"is_self"`
	PublishedCount int     `json:"published_count"`
	TotalReads     int64   `json:"total_reads"`
	TotalLikes     int64   `json:"total_likes"`
	Tags           []TagVO `json:"tags"`
}

type AuthorArticlesReq struct {
	AuthorId int64 `json:"author_id"`
	TagId    int64 `json:"tag_id"`
	Offset   int   `json:"offset"`
	Limit    int   `json:"limit"`
}

type AuthorArticleVO struct {
	Id         int64   `json:"id"`
	Title      string  `json:"title"`
	Abstract   string  `json:"abstract"`
	Ctime      string  `json:"ctime"`
	Utime      string  `json:"utime"`
	ReadCnt    int64   `json:"read_cnt"`
	LikeCnt    int64   `json:"like_cnt"`
	CollectCnt int64   `json:"collect_cnt"`
	Tags       []TagVO `json:"tags"`
}

type AuthorArticlesResp struct {
	Items []AuthorArticleVO `json:"items"`
	Total int               `json:"total"`
}

func optionalViewerID(ctx *gin.Context) int64 {
	val, ok := ctx.Get("users")
	if !ok {
		return 0
	}
	uc, ok := val.(ijwt.UserClaims)
	if !ok {
		return 0
	}
	return uc.Id
}

func toTagVOs(tags []*tagv1.Tag) []TagVO {
	out := make([]TagVO, 0, len(tags))
	for _, t := range tags {
		if t == nil || t.GetId() <= 0 {
			continue
		}
		out = append(out, TagVO{
			Id:   t.GetId(),
			Name: t.GetName(),
			Uid:  t.GetUid(),
		})
	}
	return out
}

func (h *AuthorTagHandler) ListTags(ctx *gin.Context, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.tagSvc == nil {
		return ginx.Result{Data: []TagVO{}}, nil
	}
	rpcCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Second)
	defer cancel()
	resp, err := h.tagSvc.GetTags(rpcCtx, &tagv1.GetTagsRequest{Uid: uc.Id})
	if err != nil {
		logger.WithCtx(rpcCtx, h.l).Warn("查询用户标签列表失败", logger.Int64("uid", uc.Id), logger.Error(err))
		return ginx.Result{Code: 5, Msg: "标签服务暂不可用"}, err
	}
	return ginx.Result{Data: toTagVOs(resp.GetTag())}, nil
}

func (h *AuthorTagHandler) CreateTag(ctx *gin.Context, req CreateTagReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.tagSvc == nil {
		return ginx.Result{Code: 5, Msg: "标签服务暂不可用"}, nil
	}
	name := strings.TrimSpace(req.Name)
	runeCnt := utf8.RuneCountInString(name)
	if runeCnt == 0 || runeCnt > 24 {
		return ginx.Result{Code: 4, Msg: "标签名称需为 1~24 个字符"}, nil
	}
	rpcCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Second)
	defer cancel()

	// 幂等防重：若当前用户已有同名标签，直接复用返回
	if existing, err := h.tagSvc.GetTags(rpcCtx, &tagv1.GetTagsRequest{Uid: uc.Id}); err == nil {
		for _, item := range existing.GetTag() {
			if item != nil && strings.EqualFold(strings.TrimSpace(item.GetName()), name) {
				return ginx.Result{
					Data: TagVO{Id: item.GetId(), Name: item.GetName(), Uid: uc.Id},
				}, nil
			}
		}
	}

	resp, err := h.tagSvc.CreateTag(rpcCtx, &tagv1.CreateTagRequest{
		Uid:  uc.Id,
		Name: name,
	})
	if err != nil {
		logger.WithCtx(rpcCtx, h.l).Error("创建标签失败", logger.Int64("uid", uc.Id), logger.Error(err))
		return ginx.Result{Code: 5, Msg: "创建标签失败"}, err
	}
	t := resp.GetTag()
	var id int64
	if t != nil {
		id = t.GetId()
	}
	return ginx.Result{
		Data: TagVO{Id: id, Name: name, Uid: uc.Id},
	}, nil
}

func (h *AuthorTagHandler) AttachTags(ctx *gin.Context, req AttachTagsReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if h.tagSvc == nil {
		return ginx.Result{Code: 5, Msg: "标签服务暂不可用"}, nil
	}
	biz := strings.ToLower(strings.TrimSpace(req.Biz))
	if biz == "" {
		biz = "article"
	}
	if biz != "article" {
		return ginx.Result{Code: 4, Msg: "不支持的资源类型"}, nil
	}
	if req.BizId <= 0 {
		return ginx.Result{Code: 4, Msg: "资源 ID 无效"}, nil
	}

	reqCtx := ctx.Request.Context()
	// 越权防护（IDOR）：给文章打标签前必须校验该文章归属当前创作者本人
	if biz == "article" && h.artSvc != nil {
		art, err := h.artSvc.GetById(reqCtx, req.BizId)
		if err != nil || art.Id == 0 {
			return ginx.Result{Code: 4, Msg: "文章不存在"}, nil
		}
		if art.Author.Id != uc.Id {
			logger.WithCtx(reqCtx, h.l).Warn("拦截越权绑定文章标签请求",
				logger.Int64("operator_uid", uc.Id),
				logger.Int64("owner_uid", art.Author.Id),
				logger.Int64("article_id", req.BizId))
			return ginx.Result{Code: 4, Msg: "无权操作他人文章标签"}, nil
		}
	}

	dedup := make([]int64, 0, len(req.Tids))
	seen := make(map[int64]struct{}, len(req.Tids))
	for _, tid := range req.Tids {
		if tid <= 0 {
			continue
		}
		if _, ok := seen[tid]; ok {
			continue
		}
		seen[tid] = struct{}{}
		dedup = append(dedup, tid)
		if len(dedup) >= 8 {
			break
		}
	}

	rpcCtx, cancel := context.WithTimeout(reqCtx, 3*time.Second)
	defer cancel()
	_, err := h.tagSvc.AttachTags(rpcCtx, &tagv1.AttachTagsRequest{
		Uid:   uc.Id,
		Biz:   biz,
		BizId: req.BizId,
		Tids:  dedup,
	})
	if err != nil {
		logger.WithCtx(rpcCtx, h.l).Error("绑定文章标签失败", logger.Int64("biz_id", req.BizId), logger.Error(err))
		return ginx.Result{Code: 5, Msg: "保存标签失败"}, err
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (h *AuthorTagHandler) GetBizTags(ctx *gin.Context) {
	var req GetBizTagsReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	if h.tagSvc == nil || req.BizId <= 0 {
		ctx.JSON(http.StatusOK, ginx.Result{Data: []TagVO{}})
		return
	}
	biz := strings.ToLower(strings.TrimSpace(req.Biz))
	if biz == "" {
		biz = "article"
	}
	if biz != "article" {
		ctx.JSON(http.StatusOK, ginx.Result{Data: []TagVO{}})
		return
	}
	reqCtx := ctx.Request.Context()
	viewerID := optionalViewerID(ctx)
	var ownerUID int64

	// 忽略客户端传入的 req.AuthorId，始终通过 artSvc 校验文章归属与发布状态
	if h.artSvc != nil {
		// 创作者本人编辑草稿时可读取草稿标签，公开访客仅能读取已发表文章标签
		if viewerID > 0 {
			if draft, err := h.artSvc.GetById(reqCtx, req.BizId); err == nil && draft.Id > 0 && draft.Author.Id == viewerID {
				ownerUID = draft.Author.Id
			}
		}
		if ownerUID <= 0 {
			if pub, err := h.artSvc.GetPublishedById(reqCtx, req.BizId, viewerID); err == nil && pub.Id > 0 && pub.Status == domain.ArticleStatusPublished {
				ownerUID = pub.Author.Id
			}
		}
	}
	if ownerUID <= 0 {
		ctx.JSON(http.StatusOK, ginx.Result{Data: []TagVO{}})
		return
	}

	rpcCtx, cancel := context.WithTimeout(reqCtx, 3*time.Second)
	defer cancel()
	resp, err := h.tagSvc.GetBizTags(rpcCtx, &tagv1.GetBizTagsRequest{
		Uid:   ownerUID,
		Biz:   biz,
		BizId: req.BizId,
	})
	if err != nil {
		ctx.JSON(http.StatusOK, ginx.Result{Data: []TagVO{}})
		return
	}
	ctx.JSON(http.StatusOK, ginx.Result{Data: toTagVOs(resp.GetTags())})
}

func (h *AuthorTagHandler) AuthorProfile(ctx *gin.Context) {
	authorId, err := strconv.ParseInt(strings.TrimSpace(ctx.Query("id")), 10, 64)
	if err != nil || authorId <= 0 {
		ctx.JSON(http.StatusOK, ginx.Result{Code: 4, Msg: "作者 ID 无效"})
		return
	}

	viewerID := optionalViewerID(ctx)
	reqCtx, rootSpan := authorTagTracer.Start(ctx.Request.Context(), "author.profile")
	rootSpan.SetAttributes(attribute.Int64("author_id", authorId), attribute.Int64("viewer_id", viewerID))
	defer rootSpan.End()

	if h.userSvc == nil {
		ctx.JSON(http.StatusOK, ginx.Result{Code: 5, Msg: "用户服务未就绪"})
		return
	}

	u, err := h.userSvc.Profile(reqCtx, authorId)
	if err != nil || u.Id <= 0 {
		ctx.JSON(http.StatusOK, ginx.Result{Code: 4, Msg: "创作者不存在"})
		return
	}

	nickname := strings.TrimSpace(u.Nickname)
	if nickname == "" {
		nickname = fmt.Sprintf("创作者 #%d", authorId)
	}

	vo := AuthorProfileVO{
		Id:       authorId,
		Nickname: nickname,
		AboutMe:  strings.TrimSpace(u.AboutMe),
		Ctime:    timex.FormatAPIDateTime(u.Ctime),
		IsSelf:   viewerID > 0 && viewerID == authorId,
		Tags:     []TagVO{},
	}

	rpcCtx, cancel := context.WithTimeout(reqCtx, 4*time.Second)
	defer cancel()

	var (
		followers, followees int64
		followed             bool
		tags                 []TagVO
		pubCount             int
		totalReads           int64
		totalLikes           int64
	)

	eg, egCtx := errgroup.WithContext(rpcCtx)

	// 1. 关注数 / 粉丝数与当前访客关注状态
	eg.Go(func() error {
		sCtx, sp := authorTagTracer.Start(egCtx, "author.profile.follow")
		defer sp.End()
		if h.followSvc == nil {
			return nil
		}
		if stResp, sErr := h.followSvc.GetFollowStatic(sCtx, &followv1.GetFollowStaticRequest{
			Followee: authorId,
		}); sErr == nil && stResp.GetFollowStatic() != nil {
			followers = stResp.GetFollowStatic().GetFollowers()
			followees = stResp.GetFollowStatic().GetFollowees()
		}
		if viewerID > 0 && viewerID != authorId {
			if fiResp, fErr := h.followSvc.FollowInfo(sCtx, &followv1.FollowInfoRequest{
				Follower: viewerID,
				Followee: authorId,
			}); fErr == nil && fiResp.GetFollowRelation() != nil {
				fr := fiResp.GetFollowRelation()
				followed = fr.GetFollower() > 0 && fr.GetFollowee() > 0
			}
		}
		return nil
	})

	// 2. 创作者公开标签体系
	eg.Go(func() error {
		sCtx, sp := authorTagTracer.Start(egCtx, "author.profile.tags")
		defer sp.End()
		if h.tagSvc == nil {
			return nil
		}
		if tResp, tErr := h.tagSvc.GetTags(sCtx, &tagv1.GetTagsRequest{Uid: authorId}); tErr == nil {
			tags = toTagVOs(tResp.GetTag())
		}
		return nil
	})

	// 3. 已发表作品数与累计阅读/获赞聚合
	eg.Go(func() error {
		sCtx, sp := authorTagTracer.Start(egCtx, "author.profile.stats")
		defer sp.End()
		if h.artSvc == nil {
			return nil
		}
		arts, aErr := h.artSvc.List(sCtx, authorId, 0, 100)
		if aErr != nil {
			return nil
		}
		pubIDs := make([]int64, 0, len(arts))
		for _, a := range arts {
			if a.Status == domain.ArticleStatusPublished {
				pubIDs = append(pubIDs, a.Id)
			}
		}
		pubCount = len(pubIDs)
		if h.intrSvc != nil && len(pubIDs) > 0 {
			if iResp, iErr := h.intrSvc.GetByIds(sCtx, &intrv1.GetByIdsRequest{
				Biz: "article",
				Ids: pubIDs,
			}); iErr == nil && iResp != nil {
				for _, intr := range iResp.GetIntrs() {
					if intr == nil {
						continue
					}
					totalReads += intr.GetReadCnt()
					totalLikes += intr.GetLikeCnt()
				}
			}
		}
		return nil
	})

	_ = eg.Wait()

	vo.Followers = followers
	vo.Followees = followees
	vo.Followed = followed
	if tags != nil {
		vo.Tags = tags
	}
	vo.PublishedCount = pubCount
	vo.TotalReads = totalReads
	vo.TotalLikes = totalLikes

	ctx.JSON(http.StatusOK, ginx.Result{Data: vo})
}

func (h *AuthorTagHandler) AuthorArticles(ctx *gin.Context) {
	var req AuthorArticlesReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	if req.AuthorId <= 0 {
		ctx.JSON(http.StatusOK, ginx.Result{Code: 4, Msg: "作者 ID 无效"})
		return
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	if h.artSvc == nil {
		ctx.JSON(http.StatusOK, ginx.Result{Data: AuthorArticlesResp{Items: []AuthorArticleVO{}, Total: 0}})
		return
	}

	reqCtx := ctx.Request.Context()
	rpcCtx, cancel := context.WithTimeout(reqCtx, 4*time.Second)
	defer cancel()

	allArts, err := h.artSvc.List(reqCtx, req.AuthorId, 0, 100)
	if err != nil {
		logger.WithCtx(reqCtx, h.l).Error("查询创作者公开文章失败", logger.Int64("author_id", req.AuthorId), logger.Error(err))
		ctx.JSON(http.StatusOK, ginx.Result{Code: 5, Msg: "加载作品列表失败"})
		return
	}

	// 严格只保留已公开发表（Status == ArticleStatusPublished）的作品，并通过 GetPublishedById 读取线上发布版本，
	// 防止制作库未发布草稿或缓存残留的已撤回文章内容泄漏。
	pubArts := make([]domain.Article, 0, len(allArts))
	for _, art := range allArts {
		if art.Status != domain.ArticleStatusPublished {
			continue
		}
		pub, pErr := h.artSvc.GetPublishedById(rpcCtx, art.Id, 0)
		if pErr != nil || pub.Id <= 0 || pub.Status != domain.ArticleStatusPublished {
			continue
		}
		pubArts = append(pubArts, pub)
	}

	tagMap := make(map[int64][]TagVO, len(pubArts))
	filtered := make([]domain.Article, 0, len(pubArts))
	for _, art := range pubArts {
		var artTags []TagVO
		if h.tagSvc != nil {
			if tResp, tErr := h.tagSvc.GetBizTags(rpcCtx, &tagv1.GetBizTagsRequest{
				Uid:   req.AuthorId,
				Biz:   "article",
				BizId: art.Id,
			}); tErr == nil {
				artTags = toTagVOs(tResp.GetTags())
			}
		}
		if artTags == nil {
			artTags = []TagVO{}
		}
		tagMap[art.Id] = artTags

		if req.TagId > 0 {
			matched := false
			for _, t := range artTags {
				if t.Id == req.TagId {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		filtered = append(filtered, art)
	}

	total := len(filtered)
	if offset >= total {
		ctx.JSON(http.StatusOK, ginx.Result{Data: AuthorArticlesResp{Items: []AuthorArticleVO{}, Total: total}})
		return
	}
	end := offset + limit
	if end > total {
		end = total
	}
	pageArts := filtered[offset:end]

	pageIDs := make([]int64, 0, len(pageArts))
	for _, art := range pageArts {
		pageIDs = append(pageIDs, art.Id)
	}

	intrMap := make(map[int64]*intrv1.Interactive, len(pageIDs))
	if h.intrSvc != nil && len(pageIDs) > 0 {
		if iResp, iErr := h.intrSvc.GetByIds(rpcCtx, &intrv1.GetByIdsRequest{
			Biz: "article",
			Ids: pageIDs,
		}); iErr == nil && iResp != nil {
			intrMap = iResp.GetIntrs()
		}
	}

	items := make([]AuthorArticleVO, 0, len(pageArts))
	for _, art := range pageArts {
		vo := AuthorArticleVO{
			Id:       art.Id,
			Title:    art.Title,
			Abstract: art.Abstract(),
			Ctime:    timex.FormatAPIDateTime(art.Ctime),
			Utime:    timex.FormatAPIDateTime(art.Utime),
			Tags:     tagMap[art.Id],
		}
		if intr := intrMap[art.Id]; intr != nil {
			vo.ReadCnt = intr.GetReadCnt()
			vo.LikeCnt = intr.GetLikeCnt()
			vo.CollectCnt = intr.GetCollectCnt()
		}
		items = append(items, vo)
	}

	ctx.JSON(http.StatusOK, ginx.Result{
		Data: AuthorArticlesResp{
			Items: items,
			Total: total,
		},
	})
}
