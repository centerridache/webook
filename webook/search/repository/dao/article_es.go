package dao

import (
	"context"
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/ecodeclub/ekit/slice"
	"github.com/olivere/elastic/v7"
)

var (
	reScriptOrStyle = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	reDataImageURI  = regexp.MustCompile(`(?i)data:image/[a-z0-9.+-]+(?:;base64)?,[^\s"'<>)]*`)
	reHTMLTag       = regexp.MustCompile(`<[^>]+>`)
)

// SanitizeArticleContent 清理富文本正文中的 script/style、内联 data:image base64 载荷和 HTML 标签，
// 避免 ES 索引膨胀或将 HTML/base64 噪声纳入全文检索。
func SanitizeArticleContent(raw string) string {
	if raw == "" {
		return ""
	}
	s := reScriptOrStyle.ReplaceAllString(raw, " ")
	s = reDataImageURI.ReplaceAllString(s, " ")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

const ArticleIndexName = "article_index"
const TagIndexName = "tags_index"

type Article struct {
	Id      int64    `json:"id"`
	Title   string   `json:"title"`
	Status  int32    `json:"status"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
}

type ArticleElasticDAO struct {
	client *elastic.Client
}

func NewArticleElasticDAO(client *elastic.Client) ArticleDAO {
	return &ArticleElasticDAO{client: client}
}

func (h *ArticleElasticDAO) Search(ctx context.Context, tagArtIds []int64, keywords []string) ([]Article, error) {
	queryString := strings.TrimSpace(strings.Join(keywords, " "))
	if queryString == "" {
		return []Article{}, nil
	}

	// status 精确查找：仅已发布
	statusTerm := elastic.NewTermQuery("status", 2)

	// 宁可少搜不要误搜：match 使用 AND，分析出的每个 token 须在同一字段内都命中；
	// 标题命中与正文命中二选一（minimum_should_match=1），避免「只沾一个字」的 OR 召回。
	title := elastic.NewMatchQuery("title", queryString).Operator("and")
	content := elastic.NewMatchQuery("content", queryString).Operator("and")
	textOr := elastic.NewBoolQuery().
		Should(title, content).
		MinimumShouldMatch(strconv.Itoa(1))

	and := elastic.NewBoolQuery().Must(statusTerm, textOr)

	// 标签仅用于加分排序，不得单独把未命中关键词的正文捞进来（原先与 title/content 平级 OR 会误召）
	if len(tagArtIds) > 0 {
		tagArtIdAnys := slice.Map(tagArtIds, func(idx int, src int64) any {
			return src
		})
		and = and.Should(elastic.NewTermsQuery("id", tagArtIdAnys...).Boost(2.0))
	}

	//return NewSearcher[Article](h.client, ArticleIndexName).
	//	Query(and).Do(ctx)
	resp, err := h.client.Search(ArticleIndexName).Query(and).Do(ctx)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Hits == nil {
		return []Article{}, nil
	}
	res := make([]Article, 0, len(resp.Hits.Hits))
	for _, hit := range resp.Hits.Hits {
		var art Article
		err = json.Unmarshal(hit.Source, &art)
		if err != nil {
			return nil, err
		}
		res = append(res, art)
	}
	return res, nil
}

func (h *ArticleElasticDAO) InputArticle(ctx context.Context, art Article) error {
	art.Content = SanitizeArticleContent(art.Content)
	_, err := h.client.Index().Index(ArticleIndexName).
		// 为什么要指定 ID？
		// 确保后面文章更新的时候，我们这里产生类似的两条数据，而是更新了数据
		Id(strconv.FormatInt(art.Id, 10)).
		BodyJson(art).Do(ctx)
	return err
}

func NewArticleRepository(client *elastic.Client) ArticleDAO {
	return &ArticleElasticDAO{
		client: client,
	}
}

type Searcher[T any] struct {
	client  *elastic.Client
	idxName []string
	query   elastic.Query
}

func NewSearcher[T any](client *elastic.Client, idxName ...string) *Searcher[T] {
	return &Searcher[T]{
		client:  client,
		idxName: idxName,
	}
}

func (s *Searcher[T]) Query(q elastic.Query) *Searcher[T] {
	s.query = q
	return s
}

//
//func (s *Searcher[T]) Do1(ctx context.Context) (T, error) {
//
//}

func (s *Searcher[T]) Do(ctx context.Context) ([]T, error) {
	resp, err := s.client.Search(s.idxName...).Do(ctx)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Hits == nil {
		return []T{}, nil
	}
	res := make([]T, 0, len(resp.Hits.Hits))
	for _, hit := range resp.Hits.Hits {
		var t T
		err = json.Unmarshal(hit.Source, &t)
		if err != nil {
			return nil, err
		}
		res = append(res, t)
	}
	return res, nil
}

//func (s *Searcher[T]) Resp() *elastic.SearchResult {
//
//}
