package ioc

import (
	"fmt"
	"github.com/webook-project/webook/webook/search/repository/dao"
	"github.com/olivere/elastic/v7"
	"github.com/spf13/viper"
	"time"
)

// InitESClient 读取配置文件，进行初始化ES客户端
func InitESClient() *elastic.Client {
	type Config struct {
		Url   string `yaml:"url"`
		Urls  string `yaml:"urls"`
		Sniff bool   `yaml:"sniff"`
	}
	var cfg Config
	err := viper.UnmarshalKey("es", &cfg)
	if err != nil {
		panic(fmt.Errorf("读取 ES 配置失败 %w", err))
	}
	url := cfg.Url
	if url == "" {
		url = cfg.Urls
	}
	if url == "" {
		url = "http://localhost:9200"
	}
	const timeout = 100 * time.Second
	opts := []elastic.ClientOptionFunc{
		elastic.SetURL(url),
		elastic.SetHealthcheckTimeoutStartup(timeout),
		elastic.SetSniff(cfg.Sniff),
	}
	client, err := elastic.NewClient(opts...)
	if err != nil {
		panic(err)
	}
	err = dao.InitES(client)
	if err != nil {
		panic(err)
	}
	return client
}
