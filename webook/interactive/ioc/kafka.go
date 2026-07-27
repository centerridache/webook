package ioc

import (
	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/interactive/events"
	"github.com/webook-project/webook/webook/interactive/repository/dao"
	"github.com/webook-project/webook/webook/pkg/kafkax"
	"github.com/webook-project/webook/webook/pkg/migrator/events/fixer"
	"github.com/webook-project/webook/webook/pkg/saramax"
	"github.com/spf13/viper"
)

func InitKafka() sarama.Client {
	type Config struct {
		Addrs []string `yaml:"addrs"`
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

func InitSyncProducer(client sarama.Client) sarama.SyncProducer {
	res, err := sarama.NewSyncProducerFromClient(client)
	if err != nil {
		panic(err)
	}
	return res
}

// 规避 wire 的问题
type fixerInteractive *fixer.Consumer[dao.Interactive]

// NewConsumers 面临的问题依旧是所有的 Consumer 在这里注册一下
func NewConsumers(intr *events.InteractiveReadEventBatchConsumer,
	fix *fixer.Consumer[dao.Interactive],
) []saramax.Consumer {
	return []saramax.Consumer{
		intr,
		fix,
	}
}
