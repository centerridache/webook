package tencent

import (
	"context"
	"fmt"

	"github.com/webook-project/webook/webook/pkg/ratelimit"
	"github.com/ecodeclub/ekit"
	"github.com/ecodeclub/ekit/slice"
	sms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms/v20210111"
	"go.uber.org/zap"
)

type Service struct {
	appId   *string
	sigName *string
	client  *sms.Client
	limiter ratelimit.Limiter
}

func NewService(appId string, sigName string, client *sms.Client, limiter ratelimit.Limiter) *Service {
	return &Service{
		appId:   ekit.ToPtr[string](appId),
		sigName: ekit.ToPtr[string](sigName),
		client:  client,
		limiter: limiter,
	}
}

// biz直接代表的tplId
func (s *Service) Send(ctx context.Context,
	biz string, args []string, numbers ...string) error {
	req := sms.NewSendSmsRequest()
	req.SmsSdkAppId = s.appId
	// 短信签名
	req.SignName = s.sigName
	req.TemplateId = ekit.ToPtr[string](biz)
	req.PhoneNumberSet = s.toStringPtrSlice(numbers)
	req.TemplateParamSet = s.toStringPtrSlice(args)
	resp, err := s.client.SendSms(req)
	zap.L().Debug("发送短信",
		zap.String("biz", biz),
		zap.Strings("args", args),
		zap.Strings("numbers", numbers))
	if err != nil {
		return err
	}
	// 检查短信发送状态
	for _, status := range resp.Response.SendStatusSet {
		if status.Code == nil && *status.Code != "Ok" {
			return fmt.Errorf("发送短信失败，手机号：%s，错误码：%s，错误信息：%s",
				*status.PhoneNumber, *status.Code, *status.Message)
		}
	}
	return nil
}

func (s *Service) toStringPtrSlice(src []string) []*string {
	return slice.Map[string, *string](src, func(idx int, src string) *string {
		return &src
	})
}
