package otel

import (
	traceintr "github.com/webook-project/webook/webook/pkg/grpcx/interceptors/trace"
	"google.golang.org/grpc"
)

var defaultBuilder = traceintr.NewInterceptorBuilder(nil, nil)

// UnaryClientInterceptor 在 gRPC 客户端创建子 Span，并通过 metadata 传播 TraceContext。
func UnaryClientInterceptor() grpc.UnaryClientInterceptor {
	return defaultBuilder.BuildClient()
}

// UnaryServerInterceptor 在 gRPC 服务端提取 TraceContext 并创建子 Span。
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return defaultBuilder.BuildServer()
}
