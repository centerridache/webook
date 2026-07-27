package sarama

import (
	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"testing"
)

var addrs = []string{"localhost:9094"}

func TestSyncProducer(t *testing.T) {
	cfg := sarama.NewConfig()
	cfg.Producer.Return.Successes = true
	//cfg.Producer.Partitioner = sarama.NewRandomPartitioner
	//cfg.Producer.Partitioner = sarama.NewRoundRobinPartitioner
	//
	producer, err := sarama.NewSyncProducer(addrs, cfg)
	assert.NoError(t, err)
	for i := 0; i < 100; i++ {
		_, _, err = producer.SendMessage(&sarama.ProducerMessage{
			Topic: "read_article",
			// 消息数据本体
			Value: sarama.StringEncoder(`{"aid":1,"uid":100}`),
			// 会在生产者和消费者之间传递
			//Headers: []sarama.RecordHeader{
			//	{
			//		Key:   []byte("trace_id"),
			//		Value: []byte("123456"),
			//	},
			//},
			//// 只作用于发送功能
			//Metadata: "这是一条测试消息",
		})
		assert.NoError(t, err)
	}
}

func TestAsyncProducer(t *testing.T) {
	cfg := sarama.NewConfig()
	cfg.Producer.Return.Errors = true
	cfg.Producer.Return.Successes = true
	producer, err := sarama.NewAsyncProducer(addrs, cfg)
	require.NoError(t, err)
	// 确保异步生产者的通道有足够的缓冲区
	msgCh := producer.Input()
	msgCh <- &sarama.ProducerMessage{
		Topic: "test_topic",
		Key:   sarama.StringEncoder("oid-123"),
		// 消息数据本体
		Value: sarama.StringEncoder("hello world"),
		Headers: []sarama.RecordHeader{
			{
				Key:   []byte("trace_id"),
				Value: []byte("123456"),
			},
		},
		// 只作用于发送功能
		Metadata: "这是一条测试消息",
	}
	errCh := producer.Errors()
	successCh := producer.Successes()
	select {
	case err := <-errCh:
		t.Log("发送错误", err.Err, err.Msg.Value)

	case success := <-successCh:
		t.Log("发送成功", success.Topic, success.Partition, success.Offset)

	}
}
