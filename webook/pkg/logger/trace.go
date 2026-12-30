package logger

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

// TraceFields 从 context.Context 提取活跃的 OpenTelemetry trace_id 与 span_id 字段。
func TraceFields(ctx context.Context) []Field {
	if ctx == nil {
		return nil
	}
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return nil
	}
	return []Field{
		String("trace_id", sc.TraceID().String()),
		String("span_id", sc.SpanID().String()),
	}
}

// WithCtx 自动把 ctx 中的 trace_id 与 span_id 附加到结构化日志，方便与 Zipkin 链路关联排查。
func WithCtx(ctx context.Context, l LoggerV1) LoggerV1 {
	if l == nil {
		return NopLogger{}
	}
	fields := TraceFields(ctx)
	if len(fields) == 0 {
		return l
	}
	return l.With(fields...)
}
