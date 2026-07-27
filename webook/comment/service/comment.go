package service

import (
	"context"
	"errors"
	"strings"

	"github.com/webook-project/webook/webook/comment/domain"
	"github.com/webook-project/webook/webook/comment/repository"
	"gorm.io/gorm"
)

type CommentService interface {
	// GetCommentList Comment的id为0 获取一级评论
	// 按照 ID 倒序排序
	GetCommentList(ctx context.Context, biz string, bizId, minID, limit int64) ([]domain.Comment, error)
	// DeleteComment 删除评论，删除本评论何其子评论；operatorUID 为当前登录用户
	DeleteComment(ctx context.Context, id int64, operatorUID int64) error
	// CreateComment 创建评论
	CreateComment(ctx context.Context, comment domain.Comment) error
	GetMoreReplies(ctx context.Context, rid int64, minID int64, limit int64) ([]domain.Comment, error)
}

type commentService struct {
	repo repository.CommentRepository
}

func (c *commentService) GetMoreReplies(ctx context.Context,
	rid int64,
	maxID int64, limit int64) ([]domain.Comment, error) {
	return c.repo.GetMoreReplies(ctx, rid, maxID, limit)
}

func NewCommentSvc(repo repository.CommentRepository) CommentService {
	return &commentService{
		repo: repo,
	}
}

func (c *commentService) GetCommentList(ctx context.Context, biz string,
	bizId, minID, limit int64) ([]domain.Comment, error) {
	list, err := c.repo.FindByBiz(ctx, biz, bizId, minID, limit)
	return list, err
}

func (c *commentService) DeleteComment(ctx context.Context, id int64, operatorUID int64) error {
	if operatorUID <= 0 {
		return ErrDeleteCommentNoOperator
	}
	list, err := c.repo.GetCommentByIds(ctx, []int64{id})
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return ErrDeleteCommentNotFound
	}
	cm := list[0]
	if cm.Commentator.ID == operatorUID {
		return c.repo.DeleteComment(ctx, domain.Comment{Id: id})
	}
	if strings.EqualFold(cm.Biz, "article") {
		authorID, aerr := c.repo.GetArticleAuthorID(ctx, cm.BizID)
		if aerr != nil {
			if errors.Is(aerr, gorm.ErrRecordNotFound) {
				return ErrDeleteCommentForbidden
			}
			return aerr
		}
		if authorID == operatorUID {
			return c.repo.DeleteComment(ctx, domain.Comment{Id: id})
		}
	}
	return ErrDeleteCommentForbidden
}

func (c *commentService) CreateComment(ctx context.Context, comment domain.Comment) error {
	return c.repo.CreateComment(ctx, comment)
}
