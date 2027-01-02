package dao

import (
	"context"
	"encoding/json"
	"github.com/olivere/elastic/v7"
	"strconv"
	"strings"
)

const UserIndexName = "user_index"

type User struct {
	Id       int64  `json:"id"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	Phone    string `json:"phone"`
}

type UserElasticDAO struct {
	client *elastic.Client
}

func (h *UserElasticDAO) Search(ctx context.Context, keywords []string) ([]User, error) {
	queryString := strings.TrimSpace(strings.Join(keywords, " "))
	if queryString == "" {
		return []User{}, nil
	}
	// 与文章检索一致：多词时 AND，减少误命中
	q := elastic.NewMatchQuery("nickname", queryString).Operator("and")
	resp, err := h.client.Search(UserIndexName).Query(q).Do(ctx)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Hits == nil {
		return []User{}, nil
	}
	res := make([]User, 0, len(resp.Hits.Hits))
	for _, hit := range resp.Hits.Hits {
		var u User
		err = json.Unmarshal(hit.Source, &u)
		if err != nil {
			return nil, err
		}
		res = append(res, u)
	}
	return res, nil
}

func (h *UserElasticDAO) InputUser(ctx context.Context, user User) error {
	_, err := h.client.Index().
		Index(UserIndexName).
		Id(strconv.FormatInt(user.Id, 10)).
		BodyJson(user).Do(ctx)
	return err
}

func NewUserElasticDAO(client *elastic.Client) UserDAO {
	return &UserElasticDAO{
		client: client,
	}
}
