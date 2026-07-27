package failover

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/webook-project/webook/webook/internal/service/sms"
)

type FailoverSMSService struct {
	svcs []sms.Service
	idx  uint64
}

func NewFailoverSMSService(svcs []sms.Service) *FailoverSMSService {
	return &FailoverSMSService{
		svcs: svcs,
	}
}

//func (f *FailoverSMSService) Send(ctx context.Context, tpl string, args []string, numbers ...string) error {
//	// 遍历所有的短信服务
//	for _, svc := range f.svcs {
//		err := svc.Send(ctx, tpl, args, numbers...)
//		if err == nil {
//			// 如果发送成功，直接返回
//			return nil
//		}
//		// 这边输出日志
//		log.Println("短信服务发送失败", err)
//	}
//	// 如果所有短信服务都发送失败，返回最后一个错误
//	return errors.New("所有短信服务都发送失败")
//}

func (f *FailoverSMSService) Send(ctx context.Context, tpl string, args []string, numbers ...string) error {
	// 取下一个节点作为起始索引
	idx := atomic.AddUint64(&f.idx, 1)
	length := uint64(len(f.svcs))
	for i := idx; i < idx+uint64(length); i++ {
		svc := f.svcs[int(i%length)]
		err := svc.Send(ctx, tpl, args, numbers...)
		switch err {
		case nil:
			return nil
		case context.DeadlineExceeded, context.Canceled:
			return err
		default:
			//输出日志
		}
	}
	// 如果所有短信服务都发送失败，返回最后一个错误
	return errors.New("所有短信服务都发送失败")
}
