package es

import (
	"context"
	"strings"
	"testing"
	"time"

	elastic "github.com/elastic/go-elasticsearch/v8"
	olivere "github.com/olivere/elastic/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type ElasticSearchTestSuite struct {
	suite.Suite
	es *elastic.Client
}

func (s *ElasticSearchTestSuite) SetupSuite() {
	// 官方 v8 客户端
	client, err := elastic.NewClient(elastic.Config{
		Addresses:            []string{"http://localhost:9200"},
		DiscoverNodesOnStart: false,
	})
	require.NoError(s.T(), err)
	s.es = client

	// olivere v7 客户端 - 增加以下三个配置项
	_, err = olivere.NewClient(
		olivere.SetURL("http://localhost:9200"),
		olivere.SetSniff(false),       // 禁用嗅探
		olivere.SetHealthcheck(false), // 如果依然报错，可以暂时禁用健康检查
	)
	require.NoError(s.T(), err)
}

func (s *ElasticSearchTestSuite) TestCreateIndex() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*3)
	defer cancel()
	_, _ = s.es.Indices.Delete([]string{"user_idx_live_api"}, s.es.Indices.Delete.WithContext(ctx))

	// 这是一个链式调用，你可以通过链式调用来构造复杂请求。
	// 重复创建会报错，所以你可以换一个名字
	resp, err := s.es.Indices.Create("user_idx_live_api",
		s.es.Indices.Create.WithContext(ctx),
		s.es.Indices.Create.WithBody(strings.NewReader(`
{  
  "settings": {  
    "number_of_shards": 3,  
    "number_of_replicas": 2  
  },  
  "mappings": {  
    "properties": {
      "email": {  
        "type": "text"  
      },  
      "phone": {  
        "type": "keyword"  
      },  
      "birthday": {  
        "type": "date"  
      }
    }  
  }  
}
`)))
	require.NoError(s.T(), err)
	assert.NotNil(s.T(), resp)
	assert.Equal(s.T(), 200, resp.StatusCode)
	//	respV1, err := s.olivere.CreateIndex("user_idx_live_api").Body(`
	//{
	//  "settings": {
	//    "number_of_shards": 3,
	//    "number_of_replicas": 2
	//  },
	//  "mappings": {
	//    "properties": {
	//      "email": {
	//        "type": "text"
	//      },
	//      "phone": {
	//        "type": "keyword"
	//      },
	//      "birthday": {
	//        "type": "date"
	//      }
	//    }
	//  }
	//}
	//`).Do(ctx)
}

func (s *ElasticSearchTestSuite) TestPutDoc() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*3)
	defer cancel()
	resp, err := s.es.Index("user_idx_test", strings.NewReader(`
{  
  "email": "john@example.com",  
  "phone": "1234567890",  
  "birthday": "2000-01-01"  
}
`), s.es.Index.WithContext(ctx))
	require.NoError(s.T(), err)
	require.NotNil(s.T(), resp)
	assert.Equal(s.T(), 201, resp.StatusCode)

	//respV1, err := s.olivere.Index().Index("user_idx_test").BodyJson(User{})
}

func (s *ElasticSearchTestSuite) TestGetDoc() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*3)
	defer cancel()
	//s.es.Get()
	resp, err := s.es.Search(s.es.Search.WithContext(ctx),
		s.es.Search.WithBody(strings.NewReader(`
{  
  "query": {  
    "range": {  
      "birthday": {
        "gte": "1990-01-01"
      }
    }  
  }  
}
`)))
	require.NoError(s.T(), err)
	assert.Equal(s.T(), 200, resp.StatusCode)
	//query := olivere.NewMatchQuery("email", "john")
	//olivere.NewBoolQuery().Should().Filter().Must().MustNot()
	//s.olivere.Search("user_idx_test").Query(query).Do(ctx)
}

func TestElasticSearch(t *testing.T) {
	suite.Run(t, new(ElasticSearchTestSuite))
}
