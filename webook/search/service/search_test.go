package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/search/domain"
)

type spyUserRepo struct {
	gotKeywords []string
}

func (s *spyUserRepo) InputUser(_ context.Context, _ domain.User) error { return nil }
func (s *spyUserRepo) SearchUser(_ context.Context, keywords []string) ([]domain.User, error) {
	s.gotKeywords = keywords
	return nil, nil
}

type spyArticleRepo struct {
	gotKeywords []string
}

func (s *spyArticleRepo) InputArticle(_ context.Context, _ domain.Article) error { return nil }
func (s *spyArticleRepo) SearchArticle(_ context.Context, _ int64, keywords []string) ([]domain.Article, error) {
	s.gotKeywords = keywords
	return nil, nil
}

func TestSearchService_UsesStringsFields(t *testing.T) {
	ur := &spyUserRepo{}
	ar := &spyArticleRepo{}
	svc := NewSearchService(ur, ar)

	_, err := svc.Search(context.Background(), 1, "  go   \t  kratos  \n grpc ")
	require.NoError(t, err)
	assert.Equal(t, []string{"go", "kratos", "grpc"}, ur.gotKeywords)
	assert.Equal(t, []string{"go", "kratos", "grpc"}, ar.gotKeywords)
}
