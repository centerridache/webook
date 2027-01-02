package events

import (
	"context"
	"errors"
	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
	"github.com/webook-project/webook/webook/search/service"
	"time"
)

const topicSyncAnyData = "sync_any_data_event"

type SyncDataEvent struct {
	IndexName string
	DocID     string
	Data      string
	// 假如说用于同步 user
	// IndexName = user_index
	// DocID = "123"
	// Data = {"id": 123, "email":xx, nickname: ""}
}

type SyncDataEventConsumer struct {
	svc    service.SyncService
	client sarama.Client
	l      logger.LoggerV1
}

func (a *SyncDataEventConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("search_sync_data",
		a.client)
	if err != nil {
		return err
	}
	ctx := context.Background()
	go func() {
		for {
			err := cg.Consume(ctx,
				[]string{topicSyncAnyData},
				saramax.NewHandler[SyncDataEvent](a.l, a.Consume))
			if err != nil {
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					return
				}
				a.l.Error("退出了消费循环异常", logger.Error(err))
				time.Sleep(time.Second)
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
	return err
}

func (a *SyncDataEventConsumer) Consume(sg *sarama.ConsumerMessage,
	evt SyncDataEvent) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// 在这里执行转化
	return a.svc.InputAny(ctx, evt.IndexName, evt.DocID, evt.Data)
}
