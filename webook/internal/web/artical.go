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
	biz          string
}

// SetFeedProducer 注入可选的 Feed 事件生产者（保持构造函数向后兼容既有单元测试）。
func (h *ArticleHandler) SetFeedProducer(p feedevt.Producer) {
	h.feedProducer = p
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
	// 创作者的查询接口
	// 这个是获取数据的接口，理论上来说（遵循 RESTful 规范），应该是用 GET 方法
	// GET localhost/articles => List 接口
	g.POST("/list",
		ginx.WrapBodyAndToken[ListReq, ijwt.UserClaims](h.List))
	g.POST("/recommend",
		ginx.WrapBodyAndToken[ListReq, ijwt.UserClaims](h.Recommend))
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

func (h *ArticleHandler) Recommend(ctx *gin.Context, req ListReq, uc ijwt.UserClaims) (ginx.Result, error) {
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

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
			h.l.Error("读取热榜失败", logger.Error(err))
			return nil // 热榜失败不中断流程
		}
		hotArts = arts
		span.SetAttributes(attribute.Int("articles", len(arts)))
		return nil
	})

	// 召回2：最新发布（探索池）
	eg.Go(func() error {
		spanCtx, span := articleTracer.Start(egCtx, "recommend.recall.latest",
			trace.WithAttributes(attribute.Int("limit", limit*4)))
		defer span.End()
		arts, err := h.svc.ListPub(spanCtx, time.Now(), 0, limit*4)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		latestArts = arts
		span.SetAttributes(attribute.Int("articles", len(arts)))
		return nil
	})

	// 召回3：获取当前用户的关注列表，用于打加分
	eg.Go(func() error {
		spanCtx, span := articleTracer.Start(egCtx, "recommend.recall.follow",
			trace.WithAttributes(attribute.Int64("uid", uc.Id)))
		defer span.End()
		if h.followSvc == nil {
			return nil
		}
		resp, err := h.followSvc.GetFollowee(spanCtx, &followv1.GetFolloweeRequest{
			Follower: uc.Id,
			Offset:   0,
			Limit:    500,
		})
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			h.l.Error("获取关注列表失败", logger.Error(err))
			return nil // 关注失败不中断流程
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

	// ---- 去重合并：热榜优先入 map（允许包含自己发布的文章） ----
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

	// ---- 批量获取互动数据（GetByIds 不含 uid，不返回 liked/collected） ----
	intrCtx, intrSpan := articleTracer.Start(reqCtx, "recommend.intr.GetByIds",
		trace.WithAttributes(attribute.Int("ids", len(ids))))
	defer intrSpan.End()
	intrResp, err := h.intrSvc.GetByIds(intrCtx, &intrv1.GetByIdsRequest{
		Biz: h.biz,
		Ids: ids,
	})
	if err != nil {
		intrSpan.RecordError(err)
		intrSpan.SetStatus(codes.Error, err.Error())
		return ginx.Result{Code: 5, Msg: "系统错误"}, err
	}

	// ---- 打分排序 ----
	_, rankSpan := articleTracer.Start(reqCtx, "recommend.rank",
		trace.WithAttributes(attribute.Int("limit", limit)))
	defer rankSpan.End()

	type scoredArticle struct {
		art   domain.Article
		intr  *intrv1.Interactive
		score float64
	}
	scored := make([]scoredArticle, 0, len(articles))
	for _, art := range articles {
		ageHours := time.Since(art.Utime).Hours()
		if ageHours < 0 {
			ageHours = 0
		}
		// 时间衰减：72h 半衰期
		freshness := math.Exp(-ageHours / 72)

		var hotness float64
		intr, hasIntr := intrResp.Intrs[art.Id]
		if hasIntr {
			// Bug2 修复：即使有互动数据也要保留，无数据文章 hotness=0 也能参与排序
			hotness = float64(intr.LikeCnt)*3 + float64(intr.CollectCnt)*2 + float64(intr.ReadCnt)*0.1
		}

		// 关注召回加分：作者在关注列表里，给额外权重
		followBonus := 0.0
		if _, followed := followeeSet[art.Author.Id]; followed {
			followBonus = 5.0
		}

		score := hotness*freshness + followBonus
		scored = append(scored, scoredArticle{
			art:   art,
			intr:  intr,
			score: score,
		})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	rankSpan.SetAttributes(attribute.Int("result", len(scored)))

	// ---- 组装响应 ----
	res := make([]ArticleVO, 0, len(scored))
	for _, item := range scored {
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
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "参数错误",
		})
		a.l.Error("前端输入的 ID 不对", logger.Error(err))
		return
	}

	uc := ctx.MustGet("users").(ijwt.UserClaims)
	var eg errgroup.Group
	var art domain.Article
	eg.Go(func() error {
		art, err = a.svc.GetPublishedById(ctx, id, uc.Id)
		return err
	})

	var getResp *intrv1.GetResponse
	eg.Go(func() error {
		// 这个地方可以容忍错误
		getResp, err = a.intrSvc.Get(ctx, &intrv1.GetRequest{
			Biz: a.biz, BizId: id, Uid: uc.Id,
		})
		// 这种是容错的写法
		//if err != nil {
		//	// 记录日志
		//}
		//return nil
		return err
	})

	// 在这儿等，要保证前面两个
	err = eg.Wait()
	if err != nil {
		// 代表查询出错了
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}

	// 增加阅读计数：脱离 HTTP 请求取消生命周期（保留链路 Trace 值），并设置独立超时
	reqBaseCtx := context.WithoutCancel(ctx.Request.Context())
	aid := art.Id
	if a.intrSvc != nil {
		go func() {
			rpcCtx, cancel := context.WithTimeout(reqBaseCtx, 3*time.Second)
			defer cancel()
			_, er := a.intrSvc.IncrReadCnt(rpcCtx, &intrv1.IncrReadCntRequest{
				Biz: a.biz, BizId: aid,
			})
			if er != nil {
				a.l.Error("增加阅读计数失败",
					logger.Int64("aid", aid),
					logger.Error(er))
			}
		}()
	}

	// ctx.Set("art", art)
	intr := getResp.Intr
	var followed bool
	if a.followSvc != nil && art.Author.Id > 0 && art.Author.Id != uc.Id {
		resp, ferr := a.followSvc.FollowInfo(ctx, &followv1.FollowInfoRequest{
			Follower: uc.Id,
			Followee: art.Author.Id,
		})
		switch {
		case ferr == nil:
			fr := resp.GetFollowRelation()
			followed = fr != nil && fr.GetFollower() > 0 && fr.GetFollowee() > 0
		case isFollowRelationNotFound(ferr):
			followed = false
		default:
			a.l.Warn("获取关注状态失败，尝试回退查询关注列表",
				logger.Error(ferr),
				logger.Int64("viewer_uid", uc.Id),
				logger.Int64("author_uid", art.Author.Id))
			fallback, gerr := a.followSvc.GetFollowee(ctx, &followv1.GetFolloweeRequest{
				Follower: uc.Id,
				Offset:   0,
				Limit:    1000,
			})
			if gerr != nil {
				a.l.Error("回退查询关注列表失败",
					logger.Error(gerr),
					logger.Int64("viewer_uid", uc.Id),
					logger.Int64("author_uid", art.Author.Id))
			} else {
				for _, rel := range fallback.GetFollowRelations() {
					if rel.GetFollowee() == art.Author.Id {
						followed = true
						break
					}
				}
			}
		}
	}

	// 这个功能是不是可以让前端，主动发一个 HTTP 请求，来增加一个计数？
	ctx.JSON(http.StatusOK, Result{
		Data: ArticleVO{
			Id:      art.Id,
			Title:   art.Title,
			Status:  art.Status.ToUint8(),
			Content: sanitizeArticleHTML(art.Content),
			// 要把作者信息带出去
			Author:     art.Author.Name,
			AuthorId:   art.Author.Id,
			Ctime:      timex.FormatAPIDateTime(art.Ctime),
			Utime:      timex.FormatAPIDateTime(art.Utime),
			Liked:      intr.Liked,
			Collected:  intr.Collected,
			Followed:   followed,
			IsSelf:     art.Author.Id == uc.Id,
			ViewerId:   uc.Id,
			LikeCnt:    intr.LikeCnt,
			ReadCnt:    intr.ReadCnt,
			CollectCnt: intr.CollectCnt,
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
	res, err := h.svc.List(ctx, uc.Id, req.Offset, req.Limit)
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
