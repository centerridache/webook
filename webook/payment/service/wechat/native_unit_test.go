package wechat

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/payment/domain"
	"github.com/webook-project/webook/webook/payment/events"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments"
)

type fakePaymentRepo struct {
	payment    domain.Payment
	getErr     error
	updated    domain.Payment
	updateErr  error
	updateCall int
}

func (f *fakePaymentRepo) AddPayment(ctx context.Context, pmt domain.Payment) error { return nil }
func (f *fakePaymentRepo) UpdatePayment(ctx context.Context, pmt domain.Payment) error {
	f.updateCall++
	f.updated = pmt
	return f.updateErr
}
func (f *fakePaymentRepo) FindExpiredPayment(ctx context.Context, offset int, limit int, t time.Time) ([]domain.Payment, error) {
	return nil, nil
}
func (f *fakePaymentRepo) FindExpiredPaymentByID(ctx context.Context, lastID int64, limit int, t time.Time) ([]domain.Payment, error) {
	return nil, nil
}
func (f *fakePaymentRepo) GetPayment(ctx context.Context, bizTradeNO string) (domain.Payment, error) {
	if f.getErr != nil {
		return domain.Payment{}, f.getErr
	}
	return f.payment, nil
}

type fakePaymentProducer struct {
	evts []events.PaymentEvent
	err  error
}

func (f *fakePaymentProducer) ProducePaymentEvent(ctx context.Context, evt events.PaymentEvent) error {
	f.evts = append(f.evts, evt)
	return f.err
}

func TestNewNativePaymentService_ProducerAndNotifyURL(t *testing.T) {
	t.Run("reads WECHAT_PAY_NOTIFY_URL env", func(t *testing.T) {
		t.Setenv("WECHAT_PAY_NOTIFY_URL", "https://pay.example.com/callback")
		prod := &fakePaymentProducer{}
		svc := NewNativePaymentService(nil, &fakePaymentRepo{}, prod, logger.NewNoOpLogger(), "app1", "mch1")
		assert.Equal(t, prod, svc.producer)
		assert.Equal(t, "https://pay.example.com/callback", svc.notifyURL)
	})

	t.Run("falls back to viper then dev default without hardcoded prod domain", func(t *testing.T) {
		t.Setenv("WECHAT_PAY_NOTIFY_URL", "")
		viper.Set("wechat.notify_url", "https://cfg.example.com/pay/cb")
		defer viper.Set("wechat.notify_url", "")

		svc := NewNativePaymentService(nil, &fakePaymentRepo{}, &fakePaymentProducer{}, logger.NewNoOpLogger(), "app1", "mch1")
		assert.Equal(t, "https://cfg.example.com/pay/cb", svc.notifyURL)

		viper.Set("wechat.notify_url", "")
		svc2 := NewNativePaymentService(nil, &fakePaymentRepo{}, &fakePaymentProducer{}, logger.NewNoOpLogger(), "app1", "mch1")
		assert.Equal(t, defaultDevNotifyURL, svc2.notifyURL)
		assert.NotContains(t, svc2.notifyURL, "meoying.com")
	})
}

func TestNativePaymentService_HandleCallback(t *testing.T) {
	validLocal := domain.Payment{
		BizTradeNO: "reward-100",
		Amt:        domain.Amount{Total: 500, Currency: "CNY"},
		Status:     domain.PaymentStatusInit,
	}

	t.Run("nil checks prevent panic", func(t *testing.T) {
		svc := NewNativePaymentService(nil, &fakePaymentRepo{payment: validLocal}, &fakePaymentProducer{}, logger.NewNoOpLogger(), "app1", "mch1")

		assert.Error(t, svc.HandleCallback(context.Background(), nil))
		assert.Error(t, svc.HandleCallback(context.Background(), &payments.Transaction{}))
		assert.Error(t, svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState: core.String("SUCCESS"),
		}))
		assert.Error(t, svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState: core.String("SUCCESS"),
			OutTradeNo: core.String("reward-100"),
			Appid:      core.String("app1"),
			Mchid:      core.String("mch1"),
		}))
		assert.Error(t, svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-1"),
			Appid:         core.String("app1"),
			Mchid:         core.String("mch1"),
		}))
	})

	t.Run("rejects mismatched mchid, appid, amount, currency", func(t *testing.T) {
		repo := &fakePaymentRepo{payment: validLocal}
		prod := &fakePaymentProducer{}
		svc := NewNativePaymentService(nil, repo, prod, logger.NewNoOpLogger(), "app1", "mch1")

		// wrong mchid
		err := svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-1"),
			Appid:         core.String("app1"),
			Mchid:         core.String("wrong-mch"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(500), Currency: core.String("CNY")},
		})
		assert.Error(t, err)

		// wrong appid
		err = svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-1"),
			Appid:         core.String("wrong-app"),
			Mchid:         core.String("mch1"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(500), Currency: core.String("CNY")},
		})
		assert.Error(t, err)

		// wrong amount
		err = svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-1"),
			Appid:         core.String("app1"),
			Mchid:         core.String("mch1"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(1), Currency: core.String("CNY")},
		})
		assert.Error(t, err)

		// wrong currency
		err = svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-1"),
			Appid:         core.String("app1"),
			Mchid:         core.String("mch1"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(500), Currency: core.String("USD")},
		})
		assert.Error(t, err)

		assert.Equal(t, 0, repo.updateCall)
		assert.Empty(t, prod.evts)
	})

	t.Run("success updates payment and produces event", func(t *testing.T) {
		repo := &fakePaymentRepo{payment: validLocal}
		prod := &fakePaymentProducer{}
		svc := NewNativePaymentService(nil, repo, prod, logger.NewNoOpLogger(), "app1", "mch1")

		err := svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-999"),
			Appid:         core.String("app1"),
			Mchid:         core.String("mch1"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(500), Currency: core.String("CNY")},
		})
		require.NoError(t, err)
		assert.Equal(t, "reward-100", repo.updated.BizTradeNO)
		assert.Equal(t, "wx-txn-999", repo.updated.TxnID)
		assert.Equal(t, domain.PaymentStatus(domain.PaymentStatusSuccess), repo.updated.Status)
		require.Len(t, prod.evts, 1)
		assert.Equal(t, events.PaymentEvent{
			BizTradeNO: "reward-100",
			Status:     uint8(domain.PaymentStatusSuccess),
		}, prod.evts[0])
	})

	t.Run("returns kafka producer error instead of swallowing it", func(t *testing.T) {
		repo := &fakePaymentRepo{payment: validLocal}
		kafkaErr := errors.New("kafka unavailable")
		prod := &fakePaymentProducer{err: kafkaErr}
		svc := NewNativePaymentService(nil, repo, prod, logger.NewNoOpLogger(), "app1", "mch1")

		err := svc.HandleCallback(context.Background(), &payments.Transaction{
			TradeState:    core.String("SUCCESS"),
			OutTradeNo:    core.String("reward-100"),
			TransactionId: core.String("wx-txn-999"),
			Appid:         core.String("app1"),
			Mchid:         core.String("mch1"),
			Amount:        &payments.TransactionAmount{Total: core.Int64(500), Currency: core.String("CNY")},
		})
		require.ErrorIs(t, err, kafkaErr)
	})
}
