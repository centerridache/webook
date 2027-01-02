package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/tag/domain"
	"github.com/webook-project/webook/webook/tag/repository/cache"
	"github.com/webook-project/webook/webook/tag/repository/dao"
)

type fakeTagDAO struct {
	nextID int64
	byUID  map[int64][]dao.Tag
}

func (f *fakeTagDAO) CreateTag(_ context.Context, tag dao.Tag) (int64, error) {
	f.nextID++
	tag.Id = f.nextID
	f.byUID[tag.Uid] = append(f.byUID[tag.Uid], tag)
	return tag.Id, nil
}

func (f *fakeTagDAO) CreateTagBiz(_ context.Context, _ int64, _ string, _ int64, _ []dao.TagBiz) error {
	return nil
}

func (f *fakeTagDAO) GetTagsByUid(_ context.Context, uid int64) ([]dao.Tag, error) {
	return f.byUID[uid], nil
}

func (f *fakeTagDAO) GetTagsByBiz(_ context.Context, _ int64, _ string, _ int64) ([]dao.Tag, error) {
	return nil, nil
}

func (f *fakeTagDAO) GetTags(_ context.Context, _, _ int) ([]dao.Tag, error) {
	return nil, nil
}

func (f *fakeTagDAO) GetTagsById(_ context.Context, _ []int64) ([]dao.Tag, error) {
	return nil, nil
}

type fakeTagCache struct {
	data map[int64][]domain.Tag
}

func (f *fakeTagCache) GetTags(_ context.Context, uid int64) ([]domain.Tag, error) {
	tags := f.data[uid]
	if len(tags) == 0 {
		return nil, cache.ErrKeyNotExist
	}
	return tags, nil
}

func (f *fakeTagCache) Append(_ context.Context, uid int64, tags ...domain.Tag) error {
	f.data[uid] = append(f.data[uid], tags...)
	return nil
}

func (f *fakeTagCache) DelTags(_ context.Context, uid int64) error {
	delete(f.data, uid)
	return nil
}

func TestCachedTagRepository_CreateTagCachesID(t *testing.T) {
	d := &fakeTagDAO{nextID: 100, byUID: make(map[int64][]dao.Tag)}
	c := &fakeTagCache{data: make(map[int64][]domain.Tag)}
	repo := NewTagRepository(d, c, nil)

	id, err := repo.CreateTag(context.Background(), domain.Tag{Uid: 5, Name: "backend"})
	require.NoError(t, err)
	assert.Equal(t, int64(101), id)

	cached := c.data[5]
	require.Len(t, cached, 1)
	assert.Equal(t, int64(101), cached[0].Id)
	assert.Equal(t, "backend", cached[0].Name)
}

func TestCachedTagRepository_GetTagsFallsBackToDAOAndRepopulatesCache(t *testing.T) {
	d := &fakeTagDAO{
		byUID: map[int64][]dao.Tag{
			9: {{Id: 1, Uid: 9, Name: "go"}, {Id: 2, Uid: 9, Name: "grpc"}},
		},
	}
	c := &fakeTagCache{data: make(map[int64][]domain.Tag)}
	repo := NewTagRepository(d, c, nil)

	tags, err := repo.GetTags(context.Background(), 9)
	require.NoError(t, err)
	require.Len(t, tags, 2)
	assert.Equal(t, int64(1), tags[0].Id)
	assert.Equal(t, int64(2), tags[1].Id)

	// Cache should now be populated
	require.Len(t, c.data[9], 2)
	assert.Equal(t, "go", c.data[9][0].Name)
}
