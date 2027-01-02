package service

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/ecodeclub/ekit/slice"
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	"github.com/webook-project/webook/webook/feed/domain"
	"github.com/webook-project/webook/webook/feed/repository"
	"golang.org/x/sync/errgroup"
)

type ArticleEventHandler struct {
	repo         repository.FeedEventRepo
	followClient followv1.FollowServiceClient
}

const (
	ArticleEventName = "article_event"
	// 粉丝数超过阈值走拉模型（读扩散），否则走推模型（写扩散）
	threshold = 4
)

func NewArticleEventHandler(repo repository.FeedEventRepo, client followv1.FollowServiceClient) Handler {
	return &ArticleEventHandler{
		repo:         repo,
		followClient: client,
	}
}

func (a *ArticleEventHandler) FindFeedEvents(ctx context.Context, uid, timestamp, limit int64) ([]domain.FeedEvent, error) {
	limit = clampLimit(limit)
	var (
		eg errgroup.Group
		mu sync.Mutex
	)
	events := make([]domain.FeedEvent, 0, limit*2)

	// Push Event（收件箱）
	eg.Go(func() error {
		pushEvents, err := a.repo.FindPushEventsWithTyp(ctx, ArticleEventName, uid, timestamp, limit)
		if err != nil {
			return err
		}
		mu.Lock()
		events = append(events, pushEvents...)
		mu.Unlock()
		return nil
	})

	// Pull Event（关注对象的发件箱）
	eg.Go(func() error {
		if a.followClient == nil {
			return nil
		}
		resp, rerr := a.followClient.GetFollowee(ctx, &followv1.GetFolloweeRequest{
			Follower: uid,
			Offset:   0,
			Limit:    200,
		})
		if rerr != nil {
			return rerr
		}
		relations := resp.GetFollowRelations()
		if len(relations) == 0 {
			return nil
		}
		followeeIds := slice.Map(relations, func(idx int, src *followv1.FollowRelation) int64 {
			return src.GetFollowee()
		})
		pullEvents, err := a.repo.FindPullEventsWithTyp(ctx, ArticleEventName, followeeIds, timestamp, limit)
		if err != nil {
			return err
		}
		mu.Lock()
		events = append(events, pullEvents...)
		mu.Unlock()
		return nil
	})

	if err := eg.Wait(); err != nil {
		return nil, err
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].Ctime.Unix() > events[j].Ctime.Unix()
	})

	// 按 aid 去重（同一篇文章反复编辑发布或跨越粉丝阈值切换推拉模型时不重复刷屏）
	dedup := make([]domain.FeedEvent, 0, len(events))
	seenAid := make(map[string]struct{}, len(events))
	for _, ev := range events {
		aid, _ := ev.Ext.Get("aid").AsString()
		if aid != "" {
			if _, ok := seenAid[aid]; ok {
				continue
			}
			seenAid[aid] = struct{}{}
		}
		dedup = append(dedup, ev)
		if int64(len(dedup)) >= limit {
			break
		}
	}
	return dedup, nil
}

func (a *ArticleEventHandler) CreateFeedEvent(ctx context.Context, ext domain.ExtendFields) error {
	uid, err := ext.Get("uid").AsInt64()
	if err != nil {
		return err
	}
	resp, err := a.followClient.GetFollowStatic(ctx, &followv1.GetFollowStaticRequest{
		Followee: uid,
	})
	if err != nil {
		return err
	}
	followers := int64(0)
	if resp.GetFollowStatic() != nil {
		followers = resp.GetFollowStatic().GetFollowers()
	}

	now := time.Now()
	// 粉丝数超出阈值使用拉模型（读扩散），否则使用推模型（写扩散）
	if followers > threshold {
		return a.repo.CreatePullEvent(ctx, domain.FeedEvent{
			Uid:   uid,
			Type:  ArticleEventName,
			Ctime: now,
			Ext:   ext,
		})
	}

	fresp, err := a.followClient.GetFollower(ctx, &followv1.GetFollowerRequest{
		Followee: uid,
	})
	if err != nil {
		return err
	}
	relations := fresp.GetFollowRelations()
	if len(relations) == 0 {
		// 当前尚无粉丝时同时落一条发件箱（Pull）记录：后续新关注他的读者也能立即在关注流读到他之前发的作品！
		return a.repo.CreatePullEvent(ctx, domain.FeedEvent{
			Uid:   uid,
			Type:  ArticleEventName,
			Ctime: now,
			Ext:   ext,
		})
	}
	events := make([]domain.FeedEvent, 0, len(relations))
	for _, r := range relations {
		events = append(events, domain.FeedEvent{
			Uid:   r.GetFollower(),
			Type:  ArticleEventName,
			Ctime: now,
			Ext:   ext,
		})
	}
	return a.repo.CreatePushEvents(ctx, events)
}
