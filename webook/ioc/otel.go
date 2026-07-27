package ioc

import (
	"context"

	"github.com/webook-project/webook/webook/pkg/otelx"
)

func InitOTEL() func(ctx context.Context) {
	return otelx.Init("webook")
}
