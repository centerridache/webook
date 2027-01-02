package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	"github.com/webook-project/webook/webook/comment/domain"
	"github.com/webook-project/webook/webook/comment/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type spyCommentSvc struct {
	service.CommentService
	gotLimit int64
}

func (s *spyCommentSvc) GetCommentList(_ context.Context, _ string, _, _, limit int64) ([]domain.Comment, error) {
	s.gotLimit = limit
	return nil, nil
}

func (s *spyCommentSvc) GetMoreReplies(_ context.Context, _, _, limit int64) ([]domain.Comment, error) {
	s.gotLimit = limit
	return nil, nil
}

func (s *spyCommentSvc) CreateComment(_ context.Context, _ domain.Comment) error {
	return nil
}

func TestCommentServiceServer_NilCommentAndLimitClamp(t *testing.T) {
	svc := &spyCommentSvc{}
	srv := NewGrpcServer(svc)

	_, err := srv.CreateComment(context.Background(), &commentv1.CreateCommentRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = srv.GetCommentList(context.Background(), &commentv1.CommentListRequest{Biz: "article", Bizid: 1, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, int64(20), svc.gotLimit)

	_, err = srv.GetCommentList(context.Background(), &commentv1.CommentListRequest{Biz: "article", Bizid: 1, Limit: 999})
	require.NoError(t, err)
	assert.Equal(t, int64(200), svc.gotLimit)

	_, err = srv.GetMoreReplies(context.Background(), &commentv1.GetMoreRepliesRequest{Rid: 1, Limit: 500})
	require.NoError(t, err)
	assert.Equal(t, int64(200), svc.gotLimit)
}
