package aliyun

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	dysmsapi "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/webook-project/webook/webook/internal/service/sms"
	"go.uber.org/zap"
)

// Service 使用阿里云短信服务 SendSms（模板短信），与本地生成验证码 + Redis 校验的流程配合。
// 模板变量通过 TemplateParamKeys 与 CodeService 传入的 args 按位置对应，拼成 JSON，例如 {"code":"123456"}。
// 参见：https://help.aliyun.com/zh/sms/developer-reference/api-dysmsapi-2017-05-25-sendsms
type Service struct {
	client            *dysmsapi.Client
	signName          string
	templateParamKeys []string
}

// NewService 使用已创建的 dysmsapi Client。templateParamKeys 须与控制台模板变量名一致；为空时默认为 ["code"]。
func NewService(client *dysmsapi.Client, signName string, templateParamKeys []string) *Service {
	keys := templateParamKeys
	if len(keys) == 0 {
		keys = []string{"code"}
	}
	return &Service{
		client:            client,
		signName:          signName,
		templateParamKeys: keys,
	}
}

// NewClient 使用 AccessKey 创建 dysmsapi 客户端。regionID 为空时使用 cn-hangzhou。
func NewClient(accessKeyID, accessKeySecret, regionID string) (*dysmsapi.Client, error) {
	if regionID == "" {
		regionID = "cn-hangzhou"
	}
	cfg := &openapiutil.Config{
		AccessKeyId:     tea.String(accessKeyID),
		AccessKeySecret: tea.String(accessKeySecret),
		RegionId:        tea.String(regionID),
	}
	return dysmsapi.NewClient(cfg)
}

// TryNewFromEnv 从环境变量构造短信服务。未配置 AccessKey 时返回 ok=false（非错误），便于回退到内存实现。
//
// 环境变量：
//   - ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET（推荐），或 ALIYUN_ACCESS_KEY_ID / ALIYUN_ACCESS_KEY_SECRET
//   - ALIYUN_SMS_SIGN_NAME：审核通过的短信签名（必填，否则在已配置 AK 时返回错误）
//   - ALIYUN_SMS_REGION_ID：地域，默认 cn-hangzhou
//   - ALIYUN_SMS_TEMPLATE_PARAM_KEYS：模板变量名，逗号分隔，顺序与 args 一致；默认 code（单变量验证码模板）
func TryNewFromEnv() (svc sms.Service, ok bool, err error) {
	ak := strings.TrimSpace(os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_ID"))
	if ak == "" {
		ak = strings.TrimSpace(os.Getenv("ALIYUN_ACCESS_KEY_ID"))
	}
	sk := strings.TrimSpace(os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET"))
	if sk == "" {
		sk = strings.TrimSpace(os.Getenv("ALIYUN_ACCESS_KEY_SECRET"))
	}
	if ak == "" || sk == "" {
		return nil, false, nil
	}

	signName := strings.TrimSpace(os.Getenv("ALIYUN_SMS_SIGN_NAME"))
	if signName == "" {
		return nil, true, fmt.Errorf("已配置 AccessKey 但未设置 ALIYUN_SMS_SIGN_NAME")
	}

	region := strings.TrimSpace(os.Getenv("ALIYUN_SMS_REGION_ID"))
	c, err := NewClient(ak, sk, region)
	if err != nil {
		return nil, true, err
	}

	keysStr := strings.TrimSpace(os.Getenv("ALIYUN_SMS_TEMPLATE_PARAM_KEYS"))
	var keys []string
	if keysStr != "" {
		for _, p := range strings.Split(keysStr, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				keys = append(keys, p)
			}
		}
	}

	return NewService(c, signName, keys), true, nil
}

// Send 中 biz 为阿里云控制台模板 CODE（如 SMS_123456789）；args 与构造时的 templateParamKeys 一一对应。
func (s *Service) Send(ctx context.Context, biz string, args []string, numbers ...string) error {
	_ = ctx
	if len(numbers) == 0 {
		return fmt.Errorf("阿里云短信：未指定手机号")
	}
	paramJSON, err := s.buildTemplateParam(args)
	if err != nil {
		return err
	}
	phones := normalizePhoneNumbers(numbers)
	phoneStr := strings.Join(phones, ",")

	req := &dysmsapi.SendSmsRequest{}
	req.SetSignName(s.signName).
		SetTemplateCode(biz).
		SetTemplateParam(paramJSON).
		SetPhoneNumbers(phoneStr)

	resp, err := s.client.SendSms(req)
	if err != nil {
		return err
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("阿里云短信：响应为空")
	}
	code := tea.StringValue(resp.Body.Code)
	if code != "OK" {
		return fmt.Errorf("阿里云短信发送失败 Code=%s Message=%s RequestId=%s",
			code,
			tea.StringValue(resp.Body.Message),
			tea.StringValue(resp.Body.RequestId))
	}
	zap.L().Debug("阿里云短信已提交",
		zap.String("template", biz),
		zap.Strings("phones", phones),
		zap.String("bizId", tea.StringValue(resp.Body.BizId)))
	return nil
}

func (s *Service) buildTemplateParam(args []string) (string, error) {
	if len(args) != len(s.templateParamKeys) {
		return "", fmt.Errorf("阿里云短信模板参数个数与变量名不一致: keys=%v len(args)=%d",
			s.templateParamKeys, len(args))
	}
	m := make(map[string]string, len(s.templateParamKeys))
	for i, k := range s.templateParamKeys {
		m[k] = args[i]
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func normalizePhoneNumbers(numbers []string) []string {
	out := make([]string, 0, len(numbers))
	for _, n := range numbers {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		n = strings.ReplaceAll(n, " ", "")
		if strings.HasPrefix(n, "+86") {
			n = n[len("+86"):]
		} else if strings.HasPrefix(n, "0086") {
			n = n[len("0086"):]
		}
		out = append(out, n)
	}
	return out
}
