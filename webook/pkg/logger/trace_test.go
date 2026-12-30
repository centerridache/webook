package logger

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type captureLogger struct {
	fields []Field
}

func (c *captureLogger) With(args ...Field) LoggerV1 {
	merged := make([]Field, 0, len(c.fields)+len(args))
	merged = append(merged, c.fields...)
	merged = append(merged, args...)
	return &captureLogger{fields: merged}
}

func (c *captureLogger) Debug(msg string, args ...Field) {}
func (c *captureLogger) Info(msg string, args ...Field)  { c.fields = append(c.fields, args...) }
func (c *captureLogger) Warn(msg string, args ...Field)  {}
func (c *captureLogger) Error(msg string, args ...Field) {}

func TestWithCtx_InjectsTraceAndSpanID(t *testing.T) {
	tp := sdktrace.NewTracerProvider()
	defer func() { _ = tp.Shutdown(context.Background()) }()

	ctx, span := tp.Tracer("webook/pkg/logger").Start(context.Background(), "unit.op")
	defer span.End()

	rec := &captureLogger{}
	tl := WithCtx(ctx, rec)
	tl.Info("structured log with trace")

	captured := tl.(*captureLogger).fields
	got := make(map[string]any, len(captured))
	for _, f := range captured {
		got[f.Key] = f.Value
	}
	require.Equal(t, span.SpanContext().TraceID().String(), got["trace_id"])
	require.Equal(t, span.SpanContext().SpanID().String(), got["span_id"])

	assert.Empty(t, TraceFields(context.Background()))
	assert.NotPanics(t, func() {
		WithCtx(ctx, NopLogger{}).Info("nop logger safe")
	})
}
