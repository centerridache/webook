package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	searchv1 "github.com/webook-project/webook/webook/api/proto/gen/search/v1"
	"github.com/webook-project/webook/webook/search/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type spySyncSvc struct {
	gotUser    domain.User
	gotArticle domain.Article
}

func (s *spySyncSvc) InputArticle(_ context.Context, article domain.Article) error {
	s.gotArticle = article
	return nil
}

func (s *spySyncSvc) InputUser(_ context.Context, user domain.User) error {
	s.gotUser = user
	return nil
}

func (s *spySyncSvc) InputAny(_ context.Context, _, _, _ string) error {
	return nil
}

func TestSyncServiceServer_NilChecksAndPhonePreserved(t *testing.T) {
	svc := &spySyncSvc{}
	srv := NewSyncServiceServer(svc)

	_, err := srv.InputUser(context.Background(), &searchv1.InputUserRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = srv.InputArticle(context.Background(), &searchv1.InputArticleRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = srv.InputUser(context.Background(), &searchv1.InputUserRequest{
		User: &searchv1.User{Id: 7, Email: "a@b.com", Nickname: "neo", Phone: "13800138000"},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.User{
		Id:       7,
		Email:    "a@b.com",
		Nickname: "neo",
		Phone:    "13800138000",
	}, svc.gotUser)
}
