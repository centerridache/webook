package ioc

import (
	grpcotel "github.com/webook-project/webook/webook/pkg/grpcx/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpcresolver "google.golang.org/grpc/resolver"
)

// grpcClientOpts 为 gRPC 客户端追加 etcd 发现与链路追踪拦截器（与 Gin otelgin 共用 TraceContext）。
func grpcClientOpts(bd grpcresolver.Builder, secure bool) []grpc.DialOption {
	opts := []grpc.DialOption{
		grpc.WithResolvers(bd),
		grpc.WithUnaryInterceptor(grpcotel.UnaryClientInterceptor()),
	}
	if !secure {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}
	return opts
}
