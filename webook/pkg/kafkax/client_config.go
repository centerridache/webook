package kafkax

import (
	"time"

	"github.com/IBM/sarama"
)

// ClientConfig 返回适合连接本仓库 docker-compose 里 Bitnami Kafka（KRaft）的 Sarama 配置。
// 显式 Version 可避免部分环境下协议协商异常；超时略放宽便于容器刚就绪时连接。
func ClientConfig() *sarama.Config {
	c := sarama.NewConfig()
	c.Version = sarama.V3_4_0_0
	c.Producer.Return.Successes = true
	c.Net.DialTimeout = 15 * time.Second
	c.Net.ReadTimeout = 15 * time.Second
	c.Net.WriteTimeout = 15 * time.Second
	return c
}
