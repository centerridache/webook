package repository

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/comment/repository/dao"
)

type stubCommentDAO struct {
	dao.CommentDAO
	top     []dao.Comment
	replies map[int64][]dao.Comment
}

func (s *stubCommentDAO) FindByBiz(_ context.Context, _ string, _, _, _ int64) ([]dao.Comment, error) {
	return s.top, nil
}

func (s *stubCommentDAO) FindRepliesByPID(_ context.Context, pID int64, _, _ int) ([]dao.Comment, error) {
	return s.replies[pID], nil
}

func TestCachedCommentRepo_FindByBiz_PopulatesChildren(t *testing.T) {
	d := &stubCommentDAO{
		top: []dao.Comment{
			{ID: 10, Uid: 1, Biz: "article", BizID: 7, Content: "top-10"},
			{ID: 9, Uid: 2, Biz: "article", BizID: 7, Content: "top-9"},
		},
		replies: map[int64][]dao.Comment{
			10: {
				{ID: 101, Uid: 3, Biz: "article", BizID: 7, Content: "reply-101", PID: sql.NullInt64{Int64: 10, Valid: true}},
				{ID: 102, Uid: 4, Biz: "article", BizID: 7, Content: "reply-102", PID: sql.NullInt64{Int64: 10, Valid: true}},
			},
			9: {
				{ID: 91, Uid: 5, Biz: "article", BizID: 7, Content: "reply-91", PID: sql.NullInt64{Int64: 9, Valid: true}},
			},
		},
	}

	repo := NewCommentRepo(d, nil)
	res, err := repo.FindByBiz(context.Background(), "article", 7, 100, 10)
	require.NoError(t, err)
	require.Len(t, res, 2)

	require.Len(t, res[0].Children, 2)
	assert.Equal(t, int64(101), res[0].Children[0].Id)
	assert.Equal(t, int64(1), res[0].Children[0].ParentComment.Commentator.ID)

	require.Len(t, res[1].Children, 1)
	assert.Equal(t, int64(91), res[1].Children[0].Id)
	assert.Equal(t, int64(2), res[1].Children[0].ParentComment.Commentator.ID)
}
