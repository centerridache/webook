package wechat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/payment/domain"
	"github.com/webook-project/webook/webook/payment/events"
	"github.com/webook-project/webook/webook/payment/repository"
	"github.com/webook-project/webook/webook/pkg/logger"

	"github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments/native"
)

var errUnknownTransactionState = errors.New("未知的微信事务状态")

const defaultDevNotifyURL = "http://localhost:8070/pay/callback"

type NativePaymentService struct {
	svc       *native.NativeApiService
	appID     string
	mchID     string
	notifyURL string
	repo      repository.PaymentRepository
	l         logger.LoggerV1

	// 在微信 native 里面，分别是
	// SUCCESS：支付成功
	// REFUND：转入退款
	// NOTPAY：未支付
	// CLOSED：已关闭
	// REVOKED：已撤销（付款码支付）
	// USERPAYING：用户支付中（付款码支付）
	// PAYERROR：支付失败(其他原因，如银行返回失败)
	nativeCBTypeToStatus map[string]domain.PaymentStatus
	producer             events.Producer
}

func resolveNotifyURL() string {
	if u := os.Getenv("WECHAT_PAY_NOTIFY_URL"); u != "" {
		return u
	}
	if u := viper.GetString("wechat.notify_url"); u != "" {
		return u
	}
	return defaultDevNotifyURL
}

func NewNativePaymentService(svc *native.NativeApiService,
	repo repository.PaymentRepository,
	producer events.Producer,
	l logger.LoggerV1,
	appid, mchid string) *NativePaymentService {
	return &NativePaymentService{
		l:         l,
		repo:      repo,
		svc:       svc,
		producer:  producer,
		appID:     appid,
		mchID:     mchid,
		notifyURL: resolveNotifyURL(),
		nativeCBTypeToStatus: map[string]domain.PaymentStatus{
			"SUCCESS":  domain.PaymentStatusSuccess,
			"PAYERROR": domain.PaymentStatusFailed,
			// 这个状态，有些人会考虑映射过去 PaymentStatusFailed
			"NOTPAY":     domain.PaymentStatusInit,
			"USERPAYING": domain.PaymentStatusInit,
			"CLOSED":     domain.PaymentStatusFailed,
			"REVOKED":    domain.PaymentStatusFailed,
			"REFUND":     domain.PaymentStatusRefund,
			// 其它状态你都可以加
		},
	}
}

// Prepay 为了拿到扫码支付的二维码
func (n *NativePaymentService) Prepay(ctx context.Context, pmt domain.Payment) (string, error) {
	// 唯一索引冲突
	// 业务方唤起了支付，但是没付，下一次再过来，应该换 BizTradeNO
	err := n.repo.AddPayment(ctx, pmt)
	if err != nil {
		return "", err
	}
	//sn := uuid.New().String()
	resp, result, err := n.svc.Prepay(ctx, native.PrepayRequest{
		Appid:       core.String(n.appID),
		Mchid:       core.String(n.mchID),
		Description: core.String(pmt.Description),
		// 这个地方是有讲究的
		// 选择1：业务方直接给我，我透传，我啥也不干
		// 选择2：业务方给我它的业务标识，我自己生成一个 - 担忧出现重复
		// 注意，不管你是选择 1 还是选择 2，业务方都一定要传给你（webook payment）一个唯一标识
		// Biz + BizTradeNo 唯一， biz + biz_id
		OutTradeNo: core.String(pmt.BizTradeNO),
		NotifyUrl:  core.String(n.notifyURL),
		// 设置三十分钟有效
		TimeExpire: core.Time(time.Now().Add(time.Minute * 30)),
		Amount: &native.Amount{
			Total:    core.Int64(pmt.Amt.Total),
			Currency: core.String(pmt.Amt.Currency),
		},
	})
	n.l.Debug("微信prepay响应",
		logger.Field{Key: "result", Value: result},
		logger.Field{Key: "resp", Value: resp})
	if err != nil {
		return "", err
	}
	return *resp.CodeUrl, nil
}

// SyncWechatInfo 我的兜底，就是我准备同步一下状态
func (n *NativePaymentService) SyncWechatInfo(ctx context.Context,
	bizTradeNO string) error {
	txn, _, err := n.svc.QueryOrderByOutTradeNo(ctx, native.QueryOrderByOutTradeNoRequest{
		OutTradeNo: core.String(bizTradeNO),
		Mchid:      core.String(n.mchID),
	})
	if err != nil {
		return err
	}
	return n.updateByTxn(ctx, txn)
}

func (n *NativePaymentService) FindExpiredPayment(ctx context.Context, offset, limit int, t time.Time) ([]domain.Payment, error) {
	return n.repo.FindExpiredPayment(ctx, offset, limit, t)
}

func (n *NativePaymentService) FindExpiredPaymentByID(ctx context.Context, lastID int64, limit int, t time.Time) ([]domain.Payment, error) {
	return n.repo.FindExpiredPaymentByID(ctx, lastID, limit, t)
}

func (n *NativePaymentService) GetPayment(ctx context.Context, bizTradeId string) (domain.Payment, error) {
	// 在这里，我能不能设计一个慢路径？如果要是不知道支付结果，我就去微信里面查一下？
	// 或者异步查一下？
	return n.repo.GetPayment(ctx, bizTradeId)
}

func (n *NativePaymentService) HandleCallback(ctx context.Context, txn *payments.Transaction) error {
	return n.updateByTxn(ctx, txn)
}

func (n *NativePaymentService) updateByTxn(ctx context.Context, txn *payments.Transaction) error {
	if txn == nil || txn.TradeState == nil || txn.OutTradeNo == nil || *txn.OutTradeNo == "" {
		return errors.New("微信回调交易信息不完整")
	}
	// 搞一个 status 映射的 map
	status, ok := n.nativeCBTypeToStatus[*txn.TradeState]
	if !ok {
		// 这个地方，要告警
		return fmt.Errorf("%w: %s", errUnknownTransactionState, *txn.TradeState)
	}
	if txn.Mchid != nil && n.mchID != "" && *txn.Mchid != n.mchID {
		return errors.New("微信回调商户号不匹配")
	}
	if txn.Appid != nil && n.appID != "" && *txn.Appid != n.appID {
		return errors.New("微信回调应用 ID 不匹配")
	}

	var txnID string
	if txn.TransactionId != nil {
		txnID = *txn.TransactionId
	}

	if status == domain.PaymentStatusSuccess {
		if n.mchID != "" && (txn.Mchid == nil || *txn.Mchid != n.mchID) {
			return errors.New("微信回调缺少或错误的商户号")
		}
		if n.appID != "" && (txn.Appid == nil || *txn.Appid != n.appID) {
			return errors.New("微信回调缺少或错误的应用 ID")
		}
		if txnID == "" {
			return errors.New("微信支付成功回调缺少交易单号")
		}
		if txn.Amount == nil || txn.Amount.Total == nil {
			return errors.New("微信支付成功回调缺少金额信息")
		}
		localPmt, err := n.repo.GetPayment(ctx, *txn.OutTradeNo)
		if err != nil {
			return err
		}
		if *txn.Amount.Total != localPmt.Amt.Total {
			return fmt.Errorf("微信支付金额不匹配: callback=%d local=%d", *txn.Amount.Total, localPmt.Amt.Total)
		}
		if localPmt.Amt.Currency != "" && (txn.Amount.Currency == nil || *txn.Amount.Currency != localPmt.Amt.Currency) {
			return errors.New("微信支付币种不匹配")
		}
	}

	// 核心就是更新数据库状态
	err := n.repo.UpdatePayment(ctx, domain.Payment{
		BizTradeNO: *txn.OutTradeNo,
		Status:     status,
		TxnID:      txnID,
	})
	if err != nil {
		return err
	}

	// 发送消息，有结果了总要通知业务方
	if n.producer == nil {
		return errors.New("payment event producer is nil")
	}
	err1 := n.producer.ProducePaymentEvent(ctx, events.PaymentEvent{
		BizTradeNO: *txn.OutTradeNo,
		Status:     status.AsUint8(),
	})
	if err1 != nil {
		n.l.Error("发送支付结果事件失败",
			logger.String("biz_trade_no", *txn.OutTradeNo),
			logger.Error(err1))
		return err1
	}
	return nil
}
