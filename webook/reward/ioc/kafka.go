package ioc

import (
	"github.com/IBM/sarama"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/kafkax"
	"github.com/webook-project/webook/webook/pkg/saramax"
	"github.com/webook-project/webook/webook/reward/events"
)

func InitKafka() sarama.Client {
	type Config struct {
		Addrs []string `yaml:"addrs"`
	}
	saramaCfg := kafkax.ClientConfig()
	var cfg Config
	if err := viper.UnmarshalKey("kafka", &cfg); err != nil {
		panic(err)
	}
	client, err := sarama.NewClient(cfg.Addrs, saramaCfg)
	if err != nil {
		panic(err)
	}
	return client
}

func InitConsumers(c *events.PaymentEventConsumer) []saramax.Consumer {
	return []saramax.Consumer{c}
}
