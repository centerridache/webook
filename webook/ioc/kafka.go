package ioc

import (
	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/internal/events"
	"github.com/webook-project/webook/webook/pkg/kafkax"
	"github.com/spf13/viper"
)

func InitKafka() sarama.Client {
	type Config struct {
		Addrs []string `json:"addrs"`
	}
	saramaCfg := kafkax.ClientConfig()
	var cfg Config
	err := viper.UnmarshalKey("kafka", &cfg)
	if err != nil {
		panic(err)
	}
	client, err := sarama.NewClient(cfg.Addrs, saramaCfg)
	if err != nil {
		panic(err)
	}
	return client
}

func NewSyncProducer(client sarama.Client) sarama.SyncProducer {
	res, err := sarama.NewSyncProducerFromClient(client)
	if err != nil {
		panic(err)
	}
	return res
}

func NewConsumers() []events.Consumer {
	return []events.Consumer{}
}
