package opentelemetry

import (
	"context"

	"github.com/webook-project/webook/webook/internal/service/sms"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

type Service struct {
	svc    sms.Service
	tracer trace.Tracer
}

func NewService(svc sms.Service) *Service {
	tp := otel.GetTracerProvider()
	tracer := tp.Tracer("github.com/webook-project/webook/webook/internal/service/sms")
	return &Service{
		svc:    svc,
		tracer: tracer,
	}
}

func (s *Service) Send(ctx context.Context,
	tpl string,
	args []string,
	numbers ...string) error {
	ctx, span := s.tracer.Start(ctx, "sms_send"+tpl,
		// 调用短信服务商的客户端
		trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	err := s.svc.Send(ctx, tpl, args, numbers...)
	if err != nil {
		span.RecordError(err)
	}
	return err
}
