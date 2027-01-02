package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	feedevt "github.com/webook-project/webook/webook/internal/events/feed"
	intrv1 "github.com/webook-project/webook/webook/api/proto/gen/intr/v1"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/timex"
	"github.com/ecodeclub/ekit/slice"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"
)

var articleTracer = otel.Tracer("webook/internal/web/article")

var _ handler = (*ArticleHandler)(nil)

type ArticleHandler struct {
	svc          service.ArticleService
	l            logger.LoggerV1
	intrSvc      intrv1.InteractiveServiceClient
	rewardSvc    rewardv1.RewardServiceClient
	followSvc    followv1.FollowServiceClient
	rankingRepo  repository.RankingRepository
	feedProducer feedevt.Producer
	seenStore    cache.RecommendSeenStore
	biz          string
}

// SetFeedProducer 注入可选的 Feed 事件生产者（保持构造函数向后兼容既有单元测试）。
func (h *ArticleHandler) SetFeedProducer(p feedevt.Producer) {
	h.feedProducer = p
}

// SetSeenStore 注入推荐流 Redis 已读/已曝光去重存储。
func (h *ArticleHandler) SetSeenStore(store cache.RecommendSeenStore) {
	h.seenStore = store
}

func recommendActorKey(ctx *gin.Context, viewerID int64) string {
	if viewerID > 0 {
		return fmt.Sprintf("u:%d", viewerID)
	}
	if vid := strings.TrimSpace(ctx.GetHeader("X-Visitor-Id")); vid != "" && len(vid) <= 64 {
		return "v:" + vid
	}
	if ip := strings.TrimSpace(ctx.ClientIP()); ip != "" {
		return "ip:" + ip
	}
	return "anon:guest"
}

func NewArticleHandler(svc service.ArticleService,
	// 你可以注入真的 grpc 客户端，也可以注入那个本地调用伪装的。
	intrSvc intrv1.InteractiveServiceClient,
	l logger.LoggerV1,
	rankingRepo repository.RankingRepository,
	followSvc followv1.FollowServiceClient,
	rewardSvc rewardv1.RewardServiceClient) *ArticleHandler {
	return &ArticleHandler{
		svc:         svc,
		l:           l,
		biz:         "article",
		intrSvc:     intrSvc,
		rankingRepo: rankingRepo,
		followSvc:   followSvc,
		rewardSvc:   rewardSvc,
	}
}

//type ArticleHandlerV2 struct {
//	ArticleHandler
//}
//
//func (a *ArticleHandlerV2) Like(ctx *gin.Context, req LikeReq, uc ijwt.UserClaims) (ginx.Result, error) {
//	// 重写
//}
//
//func (h *ArticleHandlerV2) RegisterRoutes(server *gin.Engine) {
//	v1 := server.Group("/api/v2")
//}

func (h *ArticleHandler) RegisterRoutes(server *gin.Engine) {
	//v1 := server.Group("/api/v1")
	//g := v1.Group("/articles")
	g := server.Group("/articles")
	// 修改
	//g.PUT("/")
	// 新增
	//g.POST("/")
	// g.DELETE("/a_id")
	// 这里需要增加一个根据特殊算法推荐给用户的文章

	g.POST("/edit", h.Edit)
	g.POST("/withdraw", h.Withdraw)
	g.POST("/publish", h.Publish)
	g.POST("/upload_image", h.UploadImage)
	// 创作者的查询接口
	// 这个是获取数据的接口，理论上来说（遵循 RESTful 规范），应该是用 GET 方法
	// GET localhost/articles => List 接口
	g.POST("/list",
		ginx.WrapBodyAndToken[ListReq, ijwt.UserClaims](h.List))
	g.POST("/recommend",
		ginx.WrapBodyV1[ListReq](h.Recommend))
	g.GET("/detail/:id", ginx.WrapToken[ijwt.UserClaims](h.Detail))

	pub := g.Group("/pub")
	pub.GET("/:id", h.PubDetail, func(ctx *gin.Context) {
		// 增加阅读计数。
		//go func() {
		//	// 开一个 goroutine，异步去执行
		//	er := a.intrSvc.IncrReadCnt(ctx, a.biz, art.Id)
		//	if er != nil {
		//		a.l.Error("增加阅读计数失败",
		//			logger.Int64("aid", art.Id),
		//			logger.Error(err))
		//	}
		//}()
	})
	// 点赞是这个接口，取消点赞也是这个接口
	// RESTful 风格
	//pub.POST("/like/:id", ginx.WrapBodyAndToken[LikeReq,
	//	ijwt.UserClaims](h.Like))
	pub.POST("/like", ginx.WrapBodyAndToken[LikeReq,
		ijwt.UserClaims](h.Like))
	pub.POST("/collect", ginx.WrapBodyAndToken[CollectReq,
		ijwt.UserClaims](h.Collect))
	pub.POST("/cancel_collect", ginx.WrapBodyAndToken[CollectReq,
		ijwt.UserClaims](h.CancelCollect))
	pub.POST("/follow", ginx.WrapBodyAndToken[CollectReq,
		ijwt.UserClaims](h.Follow))
	pub.POST("/cancel_follow", ginx.WrapBodyAndToken[CollectReq,
		ijwt.UserClaims](h.CancelFollow))
	//pub.POST("/cancel_like", ginx.WrapBodyAndToken[LikeReq,
	//	ijwt.UserClaims](h.Like))
	// 在这里定义 打赏接口
	pub.POST("/reward", ginx.WrapBodyAndToken[RewardReq,
		ijwt.UserClaims](h.Reward))
}

func (h *ArticleHandler) Recommend(ctx *gin.Context, req ListReq) (ginx.Result, error) {
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	viewerID := optionalViewerID(ctx)
	actorKey := recommendActorKey(ctx, viewerID)
	reqCtx := ctx.Request.Context()

	// ---- 多路召回（并发） ----
	var (
		hotArts     []domain.Article
		latestArts  []domain.Article
		followeeSet = make(map[int64]struct{})
	)

	eg, egCtx := errgroup.WithContext(reqCtx)

	// 召回1：热榜
	eg.Go(func() error {
		spanCtx, span := articleTracer.Start(egCtx, "recommend.recall.hot",
			trace.WithAttributes(attribute.Int("limit", limit)))
		defer span.End()
		if h.rankingRepo == nil {
			return nil
		}
		arts, err := h.rankingRepo.GetTopN(spanCtx)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			logger.WithCtx(spanCtx, h.l).Error("读取热榜失败", logger.Error(err))
			return nil
		}
		hotArts = arts
		span.SetAttributes(attribute.Int("articles", len(arts)))
		return nil
	})

	// 召回2：最新发布（探索池，扩大召回窗口以便曝光去重后仍有充足候选）
	eg.Go(func() error {
		recallSize := limit * 5
		if recallSize < 60 {
			recallSize = 60
		}
		spanCtx, span := articleTracer.Start(egCtx, "recommend.recall.latest",
			trace.WithAttributes(attribute.Int("limit", recallSize)))
		defer span.End()
		arts, err := h.svc.ListPub(spanCtx, time.Now(), 0, recallSize)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		latestArts = arts
		span.SetAttributes(attribute.Int("articles", len(arts)))
		return nil
	})

	// 召回3：已登录用户拉取关注列表用于关注加权；匿名访客自动跳过
	eg.Go(func() error {
		if viewerID <= 0 || h.followSvc == nil {
			return nil
		}
		spanCtx, span := articleTracer.Start(egCtx, "recommend.recall.follow",
			trace.WithAttributes(attribute.Int64("uid", viewerID)))
		defer span.End()
		fCtx, cancel := context.WithTimeout(spanCtx, 2*time.Second)
		defer cancel()
		resp, err := h.followSvc.GetFollowee(fCtx, &followv1.GetFolloweeRequest{
			Follower: viewerID,
			Offset:   0,
			Limit:    500,
		})
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			logger.WithCtx(spanCtx, h.l).Warn("获取关注列表失败，降级为无关注加权", logger.Error(err))
			return nil
		}
		for _, r := range resp.GetFollowRelations() {
			followeeSet[r.Followee] = struct{}{}
		}
		span.SetAttributes(attribute.Int("followees", len(followeeSet)))
		return nil
	})

	if err := eg.Wait(); err != nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, err
	}

	_, mergeSpan := articleTracer.Start(reqCtx, "recommend.merge")
	defer mergeSpan.End()

	dedup := make(map[int64]domain.Article, len(hotArts)+len(latestArts))
	for _, art := range hotArts {
		if art.Status != domain.ArticleStatusPublished {
			continue
		}
		dedup[art.Id] = art
	}
	for _, art := range latestArts {
		if art.Status != domain.ArticleStatusPublished {
			continue
		}
		if _, ok := dedup[art.Id]; !ok {
			dedup[art.Id] = art
		}
	}
	if len(dedup) == 0 {
		return ginx.Result{Data: []ArticleVO{}}, nil
	}

	ids := make([]int64, 0, len(dedup))
	articles := make([]domain.Article, 0, len(dedup))
	for id, art := range dedup {
		ids = append(ids, id)
		articles = append(articles, art)
	}
	mergeSpan.SetAttributes(attribute.Int("candidates", len(ids)))

	// ---- 批量获取互动数据（容错降级：interactive 异常时不阻断首页推荐） ----
	intrMap := make(map[int64]*intrv1.Interactive, len(ids))
	if h.intrSvc != nil {
		intrCtx, intrSpan := articleTracer.Start(reqCtx, "recommend.intr.GetByIds",
			trace.WithAttributes(attribute.Int("ids", len(ids))))
		rpcCtx, cancel := context.WithTimeout(intrCtx, 2*time.Second)
		intrResp, iErr := h.intrSvc.GetByIds(rpcCtx, &intrv1.GetByIdsRequest{
			Biz: h.biz,
			Ids: ids,
		})
		cancel()
		if iErr != nil {
			intrSpan.RecordError(iErr)
			intrSpan.SetStatus(codes.Error, iErr.Error())
			logger.WithCtx(intrCtx, h.l).Warn("推荐流获取互动计数失败，降级按时间热度推荐", logger.Error(iErr))
		} else if intrResp != nil {
			intrMap = intrResp.GetIntrs()
		}
		intrSpan.End()
	}

	// ---- 查询 Redis 已读 / 已曝光集合（Seen Filter） ----
	var seenMap map[int64]bool
	if h.seenStore != nil {
		sCtx, sSpan := articleTracer.Start(reqCtx, "recommend.seen_filter")
		var sErr error
		seenMap, sErr = h.seenStore.FilterSeen(sCtx, actorKey, ids)
		if sErr != nil {
			logger.WithCtx(sCtx, h.l).Warn("读取推荐曝光历史失败，跳过已读降权", logger.Error(sErr))
		}
		sSpan.SetAttributes(attribute.Int("seen_hits", len(seenMap)))
		sSpan.End()
	}

	// ---- 打分排序与未读优先分层 ----
	_, rankSpan := articleTracer.Start(reqCtx, "recommend.rank",
		trace.WithAttributes(attribute.Int("limit", limit)))
	defer rankSpan.End()

	type scoredArticle struct {
		art   domain.Article
		intr  *intrv1.Interactive
		score float64
	}
	unseen := make([]scoredArticle, 0, len(articles))
	seen := make([]scoredArticle, 0, len(articles))

	for _, art := range articles {
		ageHours := time.Since(art.Utime).Hours()
		if ageHours < 0 {
			ageHours = 0
		}
		freshness := math.Exp(-ageHours / 72)

		var hotness float64
		intr, hasIntr := intrMap[art.Id]
		if hasIntr && intr != nil {
			hotness = float64(intr.LikeCnt)*3 + float64(intr.CollectCnt)*2 + float64(intr.ReadCnt)*0.1
		}

		followBonus := 0.0
		if _, followed := followeeSet[art.Author.Id]; followed {
			followBonus = 5.0
		}

		item := scoredArticle{
			art:   art,
			intr:  intr,
			score: (hotness+1.0)*freshness + followBonus,
		}
		if seenMap[art.Id] {
			seen = append(seen, item)
		} else {
			unseen = append(unseen, item)
		}
	}

	sort.Slice(unseen, func(i, j int) bool {
		if unseen[i].score == unseen[j].score {
			return unseen[i].art.Id > unseen[j].art.Id
		}
		return unseen[i].score > unseen[j].score
	})
	sort.Slice(seen, func(i, j int) bool {
		if seen[i].score == seen[j].score {
			return seen[i].art.Id > seen[j].art.Id
		}
		return seen[i].score > seen[j].score
	})

	selected := make([]scoredArticle, 0, limit)
	exhaustedPool := len(unseen) == 0 && len(seen) > 0
	if exhaustedPool {
		// 候选池已全部刷完：重置该访客曝光周期，并将队首轮换一位让“换一批”有直观新变化
		if len(seen) > 1 {
			shift := int(time.Now().UnixNano()%int64(len(seen)-1)) + 1
			seen = append(seen[shift:], seen[:shift]...)
		}
		selected = append(selected, seen...)
	} else {
		// 未读文章绝对优先，不足一页时再用已读内容兜底补齐，避免小数据量站点刷出空白页
		selected = append(selected, unseen...)
		if len(selected) < limit && len(seen) > 0 {
			selected = append(selected, seen...)
		}
	}
	if len(selected) > limit {
		selected = selected[:limit]
	}
	rankSpan.SetAttributes(
		attribute.Int("unseen_candidates", len(unseen)),
		attribute.Int("result", len(selected)),
	)

	// 异步记录本次新曝光的未读文章 ID（或重置已耗尽周期）
	if h.seenStore != nil {
		exposedIDs := make([]int64, 0, len(selected))
		for _, it := range selected {
			if exhaustedPool || !seenMap[it.art.Id] {
				exposedIDs = append(exposedIDs, it.art.Id)
			}
		}
		baseCtx := context.WithoutCancel(reqCtx)
		go func(resetFirst bool, markIDs []int64) {
			sCtx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
			defer cancel()
			if resetFirst {
				_ = h.seenStore.ResetSeen(sCtx, actorKey)
			}
			if len(markIDs) > 0 {
				_ = h.seenStore.MarkSeen(sCtx, actorKey, markIDs)
			}
		}(exhaustedPool, exposedIDs)
	}

	res := make([]ArticleVO, 0, len(selected))
	for _, item := range selected {
		vo := ArticleVO{
			Id:       item.art.Id,
			Title:    item.art.Title,
			Abstract: item.art.Abstract(),
			Status:   item.art.Status.ToUint8(),
			Author:   item.art.Author.Name,
			AuthorId: item.art.Author.Id,
			Ctime:    timex.FormatAPIDateTime(item.art.Ctime),
			Utime:    timex.FormatAPIDateTime(item.art.Utime),
		}
		if item.intr != nil {
			vo.LikeCnt = item.intr.LikeCnt
			vo.ReadCnt = item.intr.ReadCnt
			vo.CollectCnt = item.intr.CollectCnt
		}
		res = append(res, vo)
	}
	return ginx.Result{Data: res}, nil
}

func (a *ArticleHandler) Like(ctx *gin.Context, req LikeReq, uc ijwt.UserClaims) (ginx.Result, error) {
	var err error
	if req.Like {
		_, err = a.intrSvc.Like(ctx, &intrv1.LikeRequest{
			Biz: a.biz, BizId: req.Id, Uid: uc.Id,
		})
	} else {
		_, err = a.intrSvc.CancelLike(ctx, &intrv1.CancelLikeRequest{
			Biz: a.biz, BizId: req.Id, Uid: uc.Id,
		})
	}

	if err != nil {
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, err
	}
	if req.Like && a.feedProducer != nil && a.svc != nil {
		baseCtx := context.WithoutCancel(ctx.Request.Context())
		aid, liker := req.Id, uc.Id
		go func() {
			fCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
			defer cancel()
			art, gErr := a.svc.GetById(fCtx, aid)
			if gErr != nil || art.Author.Id <= 0 || art.Author.Id == liker {
				return
			}
			if pErr := a.feedProducer.ProduceArticleLiked(fCtx, liker, art.Author.Id, aid, art.Title); pErr != nil {
				a.l.Error("投递点赞 Feed 事件失败", logger.Int64("aid", aid), logger.Error(pErr))
			}
		}()
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (a *ArticleHandler) Collect(ctx *gin.Context, req CollectReq, uc ijwt.UserClaims) (ginx.Result, error) {
	_, err := a.intrSvc.Collect(ctx, &intrv1.CollectRequest{
		Biz:   a.biz,
		BizId: req.Id,
		Uid:   uc.Id,
		Cid:   req.Cid,
	})
	if err != nil {
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, err
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (a *ArticleHandler) CancelCollect(ctx *gin.Context, req CollectReq, uc ijwt.UserClaims) (ginx.Result, error) {
	_, err := a.intrSvc.CancelCollect(ctx, &intrv1.CollectRequest{
		Biz:   a.biz,
		BizId: req.Id,
		Uid:   uc.Id,
	})
	if err != nil {
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, err
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (a *ArticleHandler) Follow(ctx *gin.Context, req CollectReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if a.followSvc == nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, nil
	}
	if req.Id <= 0 || req.Id == uc.Id {
		return ginx.Result{Code: 4, Msg: "参数错误"}, nil
	}
	_, err := a.followSvc.Follow(ctx, &followv1.FollowRequest{
		Follower: uc.Id,
		Followee: req.Id,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, err
	}
	if a.feedProducer != nil {
		baseCtx := context.WithoutCancel(ctx.Request.Context())
		follower, followee := uc.Id, req.Id
		go func() {
			fCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
			defer cancel()
			if pErr := a.feedProducer.ProduceUserFollowed(fCtx, follower, followee); pErr != nil {
				a.l.Error("投递关注 Feed 事件失败", logger.Int64("followee", followee), logger.Error(pErr))
			}
		}()
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (a *ArticleHandler) CancelFollow(ctx *gin.Context, req CollectReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if a.followSvc == nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, nil
	}
	if req.Id <= 0 || req.Id == uc.Id {
		return ginx.Result{Code: 4, Msg: "参数错误"}, nil
	}
	_, err := a.followSvc.CancelFollow(ctx, &followv1.CancelFollowRequest{
		Follower: uc.Id,
		Followee: req.Id,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, err
	}
	return ginx.Result{Msg: "OK"}, nil
}

func (a *ArticleHandler) PubDetail(ctx *gin.Context) {
	idstr := ctx.Param("id")
	id, err := strconv.ParseInt(idstr, 10, 64)
	if err != nil || id <= 0 {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "参数错误",
		})
		a.l.Warn("前端输入的文章 ID 非法", logger.String("id", idstr))
		return
	}

	// 支持匿名访客公开阅读；若已登录则携带真实 viewerID 以展示已赞/已藏/已关注状态
	viewerID := optionalViewerID(ctx)
	actorKey := recommendActorKey(ctx, viewerID)
	reqCtx := ctx.Request.Context()

	var (
		art     domain.Article
		getResp *intrv1.GetResponse
	)
	eg, egCtx := errgroup.WithContext(reqCtx)

	// 协程 1：读取已发布文章详情（使用独立局部变量 aErr，消除与协程 2 共享 err 的 Data Race）
	eg.Go(func() error {
		fetched, aErr := a.svc.GetPublishedById(egCtx, id, viewerID)
		if aErr != nil {
			return aErr
		}
		art = fetched
		return nil
	})

	// 协程 2：读取阅读/点赞/收藏计数（使用独立局部变量 iErr；计数服务异常时优雅降级为 0，不阻断正文阅读）
	eg.Go(func() error {
		if a.intrSvc == nil {
			return nil
		}
		iCtx, cancel := context.WithTimeout(egCtx, 2*time.Second)
		defer cancel()
		resp, iErr := a.intrSvc.Get(iCtx, &intrv1.GetRequest{
			Biz: a.biz, BizId: id, Uid: viewerID,
		})
		if iErr != nil {
			logger.WithCtx(iCtx, a.l).Warn("获取文章互动计数失败，降级为零值展示正文",
				logger.Int64("aid", id),
				logger.Error(iErr))
			return nil
		}
		getResp = resp
		return nil
	})

	if waitErr := eg.Wait(); waitErr != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}

	// 拦截已撤回或未公开发布的文章，防止通过缓存残留或猜测 ID 越权读取
	if art.Id == 0 || (art.Status != 0 && art.Status != domain.ArticleStatusPublished) {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "文章不存在或已下架",
		})
		return
	}

	// 异步累加阅读数并写入推荐流已读集合（Seen Filter），脱离 HTTP 请求取消生命周期
	reqBaseCtx := context.WithoutCancel(reqCtx)
	aid := art.Id
	if a.intrSvc != nil {
		go func() {
			rpcCtx, cancel := context.WithTimeout(reqBaseCtx, 3*time.Second)
			defer cancel()
			if _, er := a.intrSvc.IncrReadCnt(rpcCtx, &intrv1.IncrReadCntRequest{
				Biz: a.biz, BizId: aid,
			}); er != nil {
				logger.WithCtx(rpcCtx, a.l).Error("增加阅读计数失败",
					logger.Int64("aid", aid),
					logger.Error(er))
			}
		}()
	}
	if a.seenStore != nil {
		go func() {
			sCtx, cancel := context.WithTimeout(reqBaseCtx, 2*time.Second)
			defer cancel()
			_ = a.seenStore.MarkSeen(sCtx, actorKey, []int64{aid})
		}()
	}

	intr := &intrv1.Interactive{}
	if getResp != nil && getResp.GetIntr() != nil {
		intr = getResp.GetIntr()
	}

	var followed bool
	if viewerID > 0 && a.followSvc != nil && art.Author.Id > 0 && art.Author.Id != viewerID {
		fCtx, fCancel := context.WithTimeout(reqCtx, 2*time.Second)
		resp, ferr := a.followSvc.FollowInfo(fCtx, &followv1.FollowInfoRequest{
			Follower: viewerID,
			Followee: art.Author.Id,
		})
		fCancel()
		switch {
		case ferr == nil:
			fr := resp.GetFollowRelation()
			followed = fr != nil && fr.GetFollower() > 0 && fr.GetFollowee() > 0
		case isFollowRelationNotFound(ferr):
			followed = false
		default:
			logger.WithCtx(reqCtx, a.l).Warn("获取关注状态失败，尝试回退查询关注列表",
				logger.Error(ferr),
				logger.Int64("viewer_uid", viewerID),
				logger.Int64("author_uid", art.Author.Id))
			fbCtx, fbCancel := context.WithTimeout(reqCtx, 2*time.Second)
			fallback, gerr := a.followSvc.GetFollowee(fbCtx, &followv1.GetFolloweeRequest{
				Follower: viewerID,
				Offset:   0,
				Limit:    1000,
			})
			fbCancel()
			if gerr == nil {
				for _, rel := range fallback.GetFollowRelations() {
					if rel.GetFollowee() == art.Author.Id {
						followed = true
						break
					}
				}
			}
		}
	}

	ctx.JSON(http.StatusOK, Result{
		Data: ArticleVO{
			Id:         art.Id,
			Title:      art.Title,
			Status:     art.Status.ToUint8(),
			Content:    sanitizeArticleHTML(art.Content),
			Author:     art.Author.Name,
			AuthorId:   art.Author.Id,
			Ctime:      timex.FormatAPIDateTime(art.Ctime),
			Utime:      timex.FormatAPIDateTime(art.Utime),
			Liked:      intr.GetLiked(),
			Collected:  intr.GetCollected(),
			Followed:   followed,
			IsSelf:     viewerID > 0 && art.Author.Id == viewerID,
			ViewerId:   viewerID,
			LikeCnt:    intr.GetLikeCnt(),
			ReadCnt:    intr.GetReadCnt(),
			CollectCnt: intr.GetCollectCnt(),
		},
	})
}

func (a *ArticleHandler) Detail(ctx *gin.Context, usr ijwt.UserClaims) (ginx.Result, error) {
	idstr := ctx.Param("id")
	id, err := strconv.ParseInt(idstr, 10, 64)
	if err != nil {
		//ctx.JSON(http.StatusOK, )
		//a.l.Error("前端输入的 ID 不对", logger.Error(err))
		return ginx.Result{
			Code: 4,
			Msg:  "参数错误",
		}, err
	}
	art, err := a.svc.GetById(ctx, id)
	if err != nil {
		//ctx.JSON(http.StatusOK, )
		//a.l.Error("获得文章信息失败", logger.Error(err))
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, err
	}
	// 这是不借助数据库查询来判定的方法
	if art.Author.Id != usr.Id {
		//ctx.JSON(http.StatusOK)
		// 如果公司有风控系统，这个时候就要上报这种非法访问的用户了。
		//a.l.Error("非法访问文章，创作者 ID 不匹配",
		//	logger.Int64("uid", usr.Id))
		return ginx.Result{
			Code: 4,
			// 也不需要告诉前端究竟发生了什么
			Msg: "输入有误",
		}, fmt.Errorf("非法访问文章，创作者 ID 不匹配 %d", usr.Id)
	}
	return ginx.Result{
		Data: ArticleVO{
			Id:    art.Id,
			Title: art.Title,
			// 不需要这个摘要信息
			//Abstract: art.Abstract(),
			Status:  art.Status.ToUint8(),
			Content: art.Content,
			// 这个是创作者看自己的文章列表，也不需要这个字段
			//Author: art.Author
			Ctime: timex.FormatAPIDateTime(art.Ctime),
			Utime: timex.FormatAPIDateTime(art.Utime),
		},
	}, nil
}

func (h *ArticleHandler) Publish(ctx *gin.Context) {
	var req ArticleReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	c := ctx.MustGet("users")
	claims, ok := c.(ijwt.UserClaims)
	if !ok {
		// 你可以考虑监控住这里
		//ctx.AbortWithStatus(http.StatusUnauthorized)
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		h.l.Error("未发现用户的 session 信息")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = sanitizeArticleHTML(req.Content)
	startedAt := time.Now()
	rt := currentModerationRuntimeInfo()
	h.l.Info("审核配置快照",
		logger.String("provider", rt.Provider),
		logger.String("base_url", rt.BaseURL),
		logger.String("model", rt.Model),
		logger.Bool("strict_mode", rt.Strict),
		logger.Bool("api_key_loaded", rt.KeyLoaded),
		logger.String("api_key_source", rt.KeySource))
	h.l.Info("开始文章审核",
		logger.Int64("uid", claims.Id),
		logger.Int64("title_len", int64(len([]rune(req.Title)))),
		logger.Int64("content_len", int64(len([]rune(req.Content)))))
	review, err := moderateArticle(ctx, req.Title, req.Content)
	go writeModerationLog(context.Background(), claims.Id, req.Title, req.Content, review, err, startedAt)
	h.l.Info("文章审核完成",
		logger.Int64("uid", claims.Id),
		logger.String("provider", review.Provider),
		logger.Bool("allow", review.Allow),
		logger.String("reason", review.Reason),
		logger.Error(err))
	if review.Err != nil {
		h.l.Error("文章审核底层错误", logger.Error(review.Err))
	}
	if err != nil {
		h.l.Error("审核服务调用失败", logger.Error(err))
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "审核服务暂不可用",
		})
		return
	}
	if !review.Allow {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  review.Reason,
		})
		return
	}

	id, err := h.svc.Publish(ctx, req.toDomain(claims.Id))
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		// 打日志？
		h.l.Error("发表帖子失败", logger.Error(err))
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Data: id,
	})
}

func (h *ArticleHandler) Withdraw(ctx *gin.Context) {
	type Req struct {
		Id int64
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	c := ctx.MustGet("users")
	claims, ok := c.(ijwt.UserClaims)
	if !ok {
		// 你可以考虑监控住这里
		//ctx.AbortWithStatus(http.StatusUnauthorized)
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		h.l.Error("未发现用户的 session 信息")
		return
	}

	// 检测输入，跳过这一步
	// 调用 svc 的代码
	err := h.svc.Withdraw(ctx, domain.Article{
		Id: req.Id,
		Author: domain.Author{
			Id: claims.Id,
		},
	})
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		// 打日志？
		h.l.Error("保存帖子失败", logger.Error(err))
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Msg: "OK",
	})
}

func (h *ArticleHandler) Edit(ctx *gin.Context) {
	var req ArticleReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	c := ctx.MustGet("users")
	claims, ok := c.(ijwt.UserClaims)
	if !ok {
		// 你可以考虑监控住这里
		//ctx.AbortWithStatus(http.StatusUnauthorized)
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		h.l.Error("未发现用户的 session 信息")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = sanitizeArticleHTML(req.Content)
	id, err := h.svc.Save(ctx, req.toDomain(claims.Id))
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		// 打日志？
		h.l.Error("保存帖子失败", logger.Error(err))
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Data: id,
	})
}

func (h *ArticleHandler) List(ctx *gin.Context, req ListReq, uc ijwt.UserClaims) (ginx.Result, error) {
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	res, err := h.svc.List(ctx, uc.Id, offset, limit)
	if err != nil {
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, nil
	}
	// 在列表页，不显示全文，只显示一个"摘要"
	// 比如说，简单的摘要就是前几句话
	// 强大的摘要是 AI 帮你生成的
	return ginx.Result{
		Data: slice.Map[domain.Article, ArticleVO](res,
			func(idx int, src domain.Article) ArticleVO {
				return ArticleVO{
					Id:       src.Id,
					Title:    src.Title,
					Abstract: src.Abstract(),
					Status:   src.Status.ToUint8(),
					// 这个列表请求，不需要返回内容
					//Content: src.Content,
					// 这个是创作者看自己的文章列表，也不需要这个字段
					//Author: src.Author
					Ctime: timex.FormatAPIDateTime(src.Ctime),
					Utime: timex.FormatAPIDateTime(src.Utime),
				}
			}),
	}, nil
}

func (h *ArticleHandler) Reward(ctx *gin.Context, req RewardReq, uc ijwt.UserClaims) (ginx.Result, error) {
	if req.Id <= 0 || req.Amount <= 0 {
		return ginx.Result{Code: 4, Msg: "参数错误"}, nil
	}
	if h.rewardSvc == nil {
		return ginx.Result{Code: 5, Msg: "打赏服务暂不可用"}, fmt.Errorf("reward service client is nil")
	}
	reqCtx := ctx.Request.Context()
	art, err := h.svc.GetPublishedById(reqCtx, req.Id, uc.Id)
	if err != nil {
		return ginx.Result{Code: 5, Msg: "系统错误"}, err
	}
	rpcCtx, cancel := context.WithTimeout(reqCtx, 3*time.Second)
	defer cancel()
	resp, err := h.rewardSvc.PreReward(rpcCtx, &rewardv1.PreRewardRequest{
		Biz:       "article",
		BizId:     req.Id,
		Uid:       uc.Id,
		Amt:       req.Amount,
		TargetUid: art.Author.Id,
		BizName:   art.Title,
	})
	if err != nil {
		return ginx.Result{Code: 5, Msg: "打赏服务调用失败"}, err
	}
	return ginx.Result{
		Data: map[string]any{
			"codeURL": resp.GetCodeUrl(),
			"rid":     resp.GetRid(),
		},
	}, nil
}

// isFollowRelationNotFound 未关注时 follow 可能返回 gorm record not found（旧版本）或空关系（新版本）。
func isFollowRelationNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "record not found") ||
		strings.Contains(msg, "follow relation not found")
}
