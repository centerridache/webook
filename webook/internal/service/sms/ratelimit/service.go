package ratelimit

import (
	"context"
	"fmt"

	"github.com/webook-project/webook/webook/internal/service/sms"
	"github.com/webook-project/webook/webook/pkg/ratelimit"
)

var errLimited = fmt.Errorf("短信服务触发限流")

type RateLimitSMSService struct {
	svc     sms.Service
	limiter ratelimit.Limiter
}

func NewService(svc sms.Service, limiter ratelimit.Limiter) sms.Service {
	return &RateLimitSMSService{
		svc:     svc,
		limiter: limiter,
	}
}

func (s RateLimitSMSService) Send(ctx context.Context, tpl string, args []string, numbers ...string) error {
	limited, err := s.limiter.Limited(ctx, "sms:tencent")
	if err != nil {
		// 系统错误
		// 可以限流：保守策略，下游很坑的时候可以
		// 也可以不限：尽量容错策略，下游很强业务可用性高
		return fmt.Errorf("短信服务判断是否异常: %w", err)
	}
	if limited {
		return errLimited
	}
	err = s.svc.Send(ctx, tpl, args, numbers...)
	return err
}
