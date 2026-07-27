package failover

import (
	"context"
	"sync/atomic"

	"github.com/webook-project/webook/webook/internal/service/sms"
)

type TimeoutFailoverSMSService struct {
	// 服务商
	svcs []sms.Service
	idx  int32
	// 连续超时的个数
	cnt int32
	// 超时阈值,超过这个阈值,就切换到下一个服务商
	threshold int32
}

func NewTimeoutFailoverSMSService(svcs []sms.Service) *TimeoutFailoverSMSService {
	return &TimeoutFailoverSMSService{
		svcs: svcs,
		cnt:  0,
	}
}

func (t TimeoutFailoverSMSService) Send(ctx context.Context,
	tpl string, args []string, numbers ...string) error {
	idx := atomic.LoadInt32(&t.idx)
	cnt := atomic.LoadInt32(&t.cnt)
	// 如果连续超时的个数超过阈值,就切换到下一个服务商
	if cnt >= t.threshold {
		// 切换服务商,这里是后移一位
		newIdx := (idx + 1) % int32(len(t.svcs))
		if atomic.CompareAndSwapInt32(&t.idx, idx, newIdx) {
			// 切换服务商成功，往后挪一位,重置连续超时的个数
			atomic.StoreInt32(&t.cnt, 0)
		}
		// else就是出现了并发，别人换成功了

		// idx = newIdx
		idx = atomic.LoadInt32(&t.idx)
	}
	svc := t.svcs[idx]
	// 发送短信
	err := svc.Send(ctx, tpl, args, numbers...)
	switch err {
	case nil:
		// 发送成功,重置连续超时的个数
		atomic.StoreInt32(&t.cnt, 0)
		return nil
	case context.DeadlineExceeded:
		atomic.AddInt32(&t.cnt, 1)
	default:
		// 不知道什么错误
		// -超时错误，可能是偶发的，尽量在试试
		// -其他错误，切换到下一个服务商

	}
	return err
}
