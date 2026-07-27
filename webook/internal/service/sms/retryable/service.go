package retryable

import (
	"context"
	"errors"

	"github.com/webook-project/webook/webook/internal/service/sms"
)

type Service struct {
	svc      sms.Service
	retryMax int
}

func (s Service) Send(ctx context.Context,
	codeTplId string, args []string, numbers ...string) error {
	// 发送短信
	cnt := 1
	err := s.svc.Send(ctx, codeTplId, args, numbers...)
	for err != nil && cnt < s.retryMax {
		err = s.svc.Send(ctx, codeTplId, args, numbers...)
		if err == nil {
			return nil
		}
		cnt++
	}
	return errors.New("重试全部失败")
}

// 设计一个高可用的短信平套
// 1.提高可用性：重试机制，客户端限流，failover（轮询，实时监测）
// 	1.1 实时监测
// 	1.1.1 基于超时的实时监测
// 	1.1.2 基于响应时间的实时监测（比如，平均响应时间上升20%，认为是失败）
// 	1.1.3 基于长尾请求的实时监测（比如，响应时间超过 1s 的请求占比超过 10%，认为是失败）
// 	1.1.4 基于失败率的实时监测（比如，失败率超过 5%，认为是失败）
// 2.提高安全性
//	2.1 完整的资源申请与审批流程
//	2.2 鉴权
//	2.2.1 基于token的鉴权（静态，动态）
// 3 提高可观测性：日志，metrics，tracing，丰富完善的排查手段
