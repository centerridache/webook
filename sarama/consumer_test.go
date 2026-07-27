package sarama

import (
	"context"
	"log"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"golang.org/x/sync/errgroup"
)

func TestConsumer(t *testing.T) {
	cfg := sarama.NewConfig()
	cg, err := sarama.NewConsumerGroup(addrs,
		"test_group", cfg)
	assert.NoError(t, err)
	// 这里是测试，我们就控制消费三十秒
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
	defer cancel()
	// 开始消费，会在这里阻塞住
	err = cg.Consume(ctx,
		[]string{"test_topic"}, &ConsumerHandler{})
	assert.NoError(t, err)
}

type ConsumerHandler struct {
}

func (c *ConsumerHandler) Setup(session sarama.ConsumerGroupSession) error {
	// 执行一些初始化的事情
	log.Println("Handler Setup")
	// 假设要重置到 0
	var offset int64 = 0
	// 遍历所有的分区
	partitions := session.Claims()["test_topic"]
	for _, p := range partitions {
		session.ResetOffset("test_topic", p, offset, "")
	}

	return nil
}

func (c *ConsumerHandler) Cleanup(session sarama.ConsumerGroupSession) error {
	// 执行一些清理工作
	log.Println("Handler Cleanup")
	return nil
}

func (c *ConsumerHandler) ConsumeClaimV1(session sarama.ConsumerGroupSession,
	claim sarama.ConsumerGroupClaim) error {
	ch := claim.Messages()
	for msg := range ch {
		log.Println(msg)
		// 标记为消费成功
		session.MarkMessage(msg, "")
	}
	return nil
}

// 这个是异步消费，批量提交的例子
func (c *ConsumerHandler) ConsumeClaim(
	// 代表的是和kafka的会话（从建立连接到连接彻底断掉的那一段时间）
	session sarama.ConsumerGroupSession,
	claim sarama.ConsumerGroupClaim) error {
	msgs := claim.Messages()
	//for msg := range msgs {
	//	m1 := msg
	//	go func() {
	//		// 消费msg
	//		log.Println(string(m1.Value))
	//	}()
	//}
	const batchSize = 10
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)

		var eg errgroup.Group
		var last *sarama.ConsumerMessage
		for i := 0; i < batchSize; i++ {
			done := false
			select {
			case <-ctx.Done():
				done = true
			case msg, ok := <-msgs:
				if !ok {
					cancel()
					// 消费者被关闭了
					return nil
				}
				last = msg
				eg.Go(func() error {
					// 在这里消费
					time.Sleep(time.Second)
					// 在这里重试
					log.Println(string(msg.Value))
					return nil
				})
			}
			if done {
				break
			}
		}
		cancel()
		err := eg.Wait()
		if err != nil {
			// 记录在日志
			continue
		}
		if last != nil {
			session.MarkMessage(last, "")
		}
	}
}

type MyBizMsg struct {
	Name string
}
