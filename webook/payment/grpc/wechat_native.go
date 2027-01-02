package grpc

import (
	"context"

	pmtv1 "github.com/webook-project/webook/webook/api/proto/gen/payment/v1"
	"github.com/webook-project/webook/webook/payment/domain"
	"github.com/webook-project/webook/webook/payment/service/wechat"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type nativePaymentService interface {
	Prepay(ctx context.Context, pmt domain.Payment) (string, error)
	GetPayment(ctx context.Context, bizTradeId string) (domain.Payment, error)
}

type WechatServiceServer struct {
	pmtv1.UnimplementedWechatPaymentServiceServer
	svc nativePaymentService
}

func NewWechatServiceServer(svc *wechat.NativePaymentService) *WechatServiceServer {
	s := &WechatServiceServer{}
	if svc != nil {
		s.svc = svc
	}
	return s
}

func (s *WechatServiceServer) Register(server *grpc.Server) {
	pmtv1.RegisterWechatPaymentServiceServer(server, s)
}

func (s *WechatServiceServer) GetPayment(ctx context.Context, req *pmtv1.GetPaymentRequest) (*pmtv1.GetPaymentResponse, error) {
	p, err := s.svc.GetPayment(ctx, req.GetBizTradeNo())
	if err != nil {
		return nil, err
	}
	return &pmtv1.GetPaymentResponse{
		Status: pmtv1.PaymentStatus(p.Status),
	}, nil
}

func (s *WechatServiceServer) NativePrePay(ctx context.Context, request *pmtv1.PrePayRequest) (*pmtv1.NativePrePayResponse, error) {
	if request == nil || request.GetAmt() == nil {
		return nil, status.Error(codes.InvalidArgument, "amount must not be nil")
	}
	if request.GetAmt().GetTotal() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount total must be positive")
	}
	if request.GetBizTradeNo() == "" {
		return nil, status.Error(codes.InvalidArgument, "biz_trade_no must not be empty")
	}
	codeURL, err := s.svc.Prepay(ctx, domain.Payment{
		Amt: domain.Amount{
			Currency: request.GetAmt().GetCurrency(),
			Total:    request.GetAmt().GetTotal(),
		},
		BizTradeNO:  request.GetBizTradeNo(),
		Description: request.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return &pmtv1.NativePrePayResponse{
		CodeUrl: codeURL,
	}, nil
}
