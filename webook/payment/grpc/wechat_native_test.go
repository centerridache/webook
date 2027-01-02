package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	pmtv1 "github.com/webook-project/webook/webook/api/proto/gen/payment/v1"
	"github.com/webook-project/webook/webook/payment/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubNativePaymentSvc struct {
	prepayCalled bool
	gotPmt       domain.Payment
	codeURL      string
	err          error
}

func (s *stubNativePaymentSvc) Prepay(ctx context.Context, pmt domain.Payment) (string, error) {
	s.prepayCalled = true
	s.gotPmt = pmt
	return s.codeURL, s.err
}

func (s *stubNativePaymentSvc) GetPayment(ctx context.Context, bizTradeId string) (domain.Payment, error) {
	return domain.Payment{}, nil
}

func TestWechatServiceServer_NativePrePay_Validation(t *testing.T) {
	invalidCases := []struct {
		name string
		req  *pmtv1.PrePayRequest
	}{
		{name: "nil request", req: nil},
		{name: "nil amt", req: &pmtv1.PrePayRequest{BizTradeNo: "reward-1"}},
		{name: "zero total", req: &pmtv1.PrePayRequest{BizTradeNo: "reward-1", Amt: &pmtv1.Amount{Total: 0, Currency: "CNY"}}},
		{name: "negative total", req: &pmtv1.PrePayRequest{BizTradeNo: "reward-1", Amt: &pmtv1.Amount{Total: -10, Currency: "CNY"}}},
		{name: "empty biz_trade_no", req: &pmtv1.PrePayRequest{BizTradeNo: "", Amt: &pmtv1.Amount{Total: 100, Currency: "CNY"}}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubNativePaymentSvc{}
			srv := &WechatServiceServer{svc: svc}
			_, err := srv.NativePrePay(context.Background(), tc.req)
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.False(t, svc.prepayCalled)
		})
	}

	t.Run("valid request succeeds", func(t *testing.T) {
		svc := &stubNativePaymentSvc{codeURL: "weixin://ok"}
		srv := &WechatServiceServer{svc: svc}
		resp, err := srv.NativePrePay(context.Background(), &pmtv1.PrePayRequest{
			BizTradeNo:  "reward-99",
			Description: "tip",
			Amt:         &pmtv1.Amount{Total: 100, Currency: "CNY"},
		})
		require.NoError(t, err)
		assert.Equal(t, "weixin://ok", resp.CodeUrl)
		assert.True(t, svc.prepayCalled)
		assert.Equal(t, int64(100), svc.gotPmt.Amt.Total)
		assert.Equal(t, "reward-99", svc.gotPmt.BizTradeNO)
	})
}
