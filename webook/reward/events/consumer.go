package events

import (
	"context"
	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/webook-project/webook/webook/pkg/saramax"
	"github.com/webook-project/webook/webook/reward/domain"
	"github.com/webook-project/webook/webook/reward/service"
	"strings"
	"time"
)

type PaymentEvent struct {
	// biz string
	BizTradeNO string
	Status     uint8
}

func (p PaymentEvent) ToDomainStatus() domain.RewardStatus {
	// 	PaymentStatusInit
	//	PaymentStatusSuccess
	//	PaymentStatusFailed
	//	PaymentStatusRefund
	switch p.Status {
	// 这里不能引用 payment 里面的定义，只能手写
	case 1:
		return domain.RewardStatusInit
	case 2:
		return domain.RewardStatusPayed
	case 3, 4:
		return domain.RewardStatusFailed
	default:
		return domain.RewardStatusUnknown
	}
}

type PaymentEventConsumer struct {
	client sarama.Client
	l      logger.LoggerV1
	svc    service.RewardService
}

func NewPaymentEventConsumer(
	client sarama.Client,
	l logger.LoggerV1,
	svc service.RewardService,
) *PaymentEventConsumer {
	return &PaymentEventConsumer{
		client: client,
		l:      l,
		svc:    svc,
	}
}

// Start 这边就是自己启动 goroutine 了
func (r *PaymentEventConsumer) Start() error {
	cg, err := sarama.NewConsumerGroupFromClient("reward",
		r.client)
	if err != nil {
		return err
	}
	go func() {
		r.consumeLoop(context.Background(), cg, time.Second)
	}()
	return nil
}

func (r *PaymentEventConsumer) consumeLoop(ctx context.Context, cg sarama.ConsumerGroup, backoff time.Duration) {
	if backoff <= 0 {
		backoff = time.Second
	}
	for {
		err := cg.Consume(ctx,
			[]string{"payment_events"},
			saramax.NewHandler[PaymentEvent](r.l, r.Consume))
		if err != nil {
			r.l.Error("退出了消费循环异常", logger.Error(err))
		}
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (r *PaymentEventConsumer) Consume(
	msg *sarama.ConsumerMessage,
	evt PaymentEvent) error {
	// 不是我们的，我只处理 reward
	// biz_trade_no 是以 reward 为开头的
	if !strings.HasPrefix(evt.BizTradeNO, "reward") {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*3)
	defer cancel()
	return r.svc.UpdateReward(ctx, evt.BizTradeNO, evt.ToDomainStatus())
}
