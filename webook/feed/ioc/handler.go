package ioc

import (
	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	"github.com/webook-project/webook/webook/feed/repository"
	"github.com/webook-project/webook/webook/feed/service"
)

func RegisterHandler(repo repository.FeedEventRepo, followClient followv1.FollowServiceClient) map[string]service.Handler {
	articleHandler := service.NewArticleEventHandler(repo, followClient)
	followHanlder := service.NewFollowEventHandler(repo)
	likeHandler := service.NewLikeEventHandler(repo)
	commentHandler := service.NewCommentEventHandler(repo)
	return map[string]service.Handler{
		service.ArticleEventName: articleHandler,
		service.FollowEventName:  followHanlder,
		service.LikeEventName:    likeHandler,
		service.CommentEventName: commentHandler,
	}
}
