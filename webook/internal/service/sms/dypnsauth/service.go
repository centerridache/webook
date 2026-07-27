// Package dypnsauth 对接阿里云号码认证「短信认证」：SendSmsVerifyCode / CheckSmsVerifyCode。
// 文档：https://help.aliyun.com/zh/pnvs/getting-started/sms-authentication-service-novice-guide
package dypnsauth

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	dypnsapi "github.com/alibabacloud-go/dypnsapi-20170525/v3/client"
	"github.com/alibabacloud-go/tea/tea"
	"go.uber.org/zap"
)

// Service 短信认证（验证码由阿里云生成并下发，业务侧通过 CheckSmsVerifyCode 核验）。
type Service struct {
	client       *dypnsapi.Client
	signName     string
	templateCode string
	// templateParam：与 OpenAPI 控制台示例一致时可传模板全文（含 ${code}、${min}）；
	// 部分文档写法为 JSON 如 {"code":"##code##","min":"5"}，以控制台/调试通过的为准。
	templateParam string
	codeLength    int64
	validSeconds  int64
	sendInterval  int64
}

// NewService 创建短信认证客户端。templateParam 为空时默认 {"code":"##code##"}（仅适合简单模板）。
// 双变量或与官方示例一致时，请传入控制台模板全文，例如：
// 您的验证码为${code}。尊敬的客户，以上验证码${min}分钟内有效，请注意保密，切勿告知他人。
// 也可传 JSON 形式 {"code":"##code##","min":"5"}，以接口实际校验通过的为准。
func NewService(client *dypnsapi.Client, signName, templateCode, templateParam string, codeLength, validSeconds, sendInterval int64) *Service {
	if templateParam == "" {
		templateParam = `{"code":"##code##"}`
	}
	if codeLength == 0 {
		codeLength = 6
	}
	if validSeconds == 0 {
		validSeconds = 300
	}
	if sendInterval == 0 {
		sendInterval = 60
	}
	return &Service{
		client:        client,
		signName:      signName,
		templateCode:  templateCode,
		templateParam: templateParam,
		codeLength:    codeLength,
		validSeconds:  validSeconds,
		sendInterval:  sendInterval,
	}
}

// NewClient 使用 AccessKey 创建 Dypns API 客户端。
// Endpoint 默认 dypnsapi.aliyuncs.com（与官方示例一致）；ALIYUN_DYPNS_ENDPOINT 可覆盖。
// regionID 仅在有值时写入 Config（官方最小示例可不设 RegionId，仅 Endpoint + AK/SK）。
func NewClient(accessKeyID, accessKeySecret, regionID string) (*dypnsapi.Client, error) {
	endpoint := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_ENDPOINT"))
	if endpoint == "" {
		endpoint = "dypnsapi.aliyuncs.com"
	}
	rid := strings.TrimSpace(regionID)
	if rid == "" {
		rid = "cn-hangzhou"
	}
	cfg := &openapiutil.Config{
		AccessKeyId:     tea.String(accessKeyID),
		AccessKeySecret: tea.String(accessKeySecret),
		Endpoint:        tea.String(endpoint),
		RegionId:        tea.String(rid),
	}
	return dypnsapi.NewClient(cfg)
}

// TryNewFromEnv 从环境变量构造服务。未配置 AccessKey 时 ok=false。
//
// ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET（或 ALIYUN_ACCESS_KEY_ID / ALIYUN_ACCESS_KEY_SECRET）
// ALIYUN_DYPNS_SIGN_NAME、ALIYUN_DYPNS_TEMPLATE_CODE 必填；
// 可选：ALIYUN_DYPNS_REGION_ID、ALIYUN_DYPNS_ENDPOINT（默认 dypnsapi.aliyuncs.com）、
// ALIYUN_DYPNS_TEMPLATE_PARAM、ALIYUN_DYPNS_TEMPLATE_MINUTES、ALIYUN_DYPNS_CODE_LENGTH、
// ALIYUN_DYPNS_VALID_SECONDS、ALIYUN_DYPNS_SEND_INTERVAL_SECONDS。
//
// ALIYUN_DYPNS_TEMPLATE_PARAM：推荐与控制台/OpenAPI 调试一致——可为模板全文（含 ${code} ${min}），
// 或为 JSON {"code":"##code##","min":"5"}。未设置且配置了 ALIYUN_DYPNS_TEMPLATE_MINUTES 时会自动生成 JSON。
func TryNewFromEnv() (svc *Service, ok bool, err error) {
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

	sign := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_SIGN_NAME"))
	tpl := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_TEMPLATE_CODE"))
	if sign == "" || tpl == "" {
		return nil, true, fmt.Errorf("短信认证需设置 ALIYUN_DYPNS_SIGN_NAME 与 ALIYUN_DYPNS_TEMPLATE_CODE")
	}

	region := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_REGION_ID"))
	c, err := NewClient(ak, sk, region)
	if err != nil {
		return nil, true, err
	}

	param := templateParamFromEnv()
	cl := int64Env("ALIYUN_DYPNS_CODE_LENGTH", 6)
	vs := int64Env("ALIYUN_DYPNS_VALID_SECONDS", 300)
	iv := int64Env("ALIYUN_DYPNS_SEND_INTERVAL_SECONDS", 60)

	return NewService(c, sign, tpl, param, cl, vs, iv), true, nil
}

func int64Env(key string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// templateParamFromEnv 优先使用 ALIYUN_DYPNS_TEMPLATE_PARAM；为空且设置了
// ALIYUN_DYPNS_TEMPLATE_MINUTES 时生成 {"code":"##code##","min":"..."}（双变量模板）。
func templateParamFromEnv() string {
	explicit := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_TEMPLATE_PARAM"))
	if explicit != "" {
		return explicit
	}
	minStr := strings.TrimSpace(os.Getenv("ALIYUN_DYPNS_TEMPLATE_MINUTES"))
	if minStr != "" {
		return fmt.Sprintf(`{"code":"##code##","min":%q}`, minStr)
	}
	return ""
}

// SendAuthCode 调用 SendSmsVerifyCode；验证码由阿里云生成并写入短信。
func (s *Service) SendAuthCode(ctx context.Context, phone string) error {
	_ = ctx
	pn := normalizePhoneNumber(phone)
	req := &dypnsapi.SendSmsVerifyCodeRequest{}
	req.SetPhoneNumber(pn).
		SetSignName(s.signName).
		SetTemplateCode(s.templateCode).
		SetTemplateParam(s.templateParam).
		SetCodeLength(s.codeLength).
		SetValidTime(s.validSeconds).
		SetInterval(s.sendInterval)
	// 与 OpenAPI 控制台生成示例一致：国内号用 11 位 PhoneNumber，不传 CountryCode（默认 86）。
	// 若同时传 CountryCode=86 与 86 开头的 PhoneNumber，部分账号会报 isv.INVALID_PARAMETERS / 签名或者模版无效。

	resp, err := s.client.SendSmsVerifyCode(req)
	if err != nil {
		return err
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("短信认证发送：响应为空")
	}
	if !tea.BoolValue(resp.Body.Success) || tea.StringValue(resp.Body.Code) != "OK" {
		return fmt.Errorf("短信认证发送失败 Code=%s Message=%s RequestId=%s (请核对控制台：签名与模板CODE是否绑定、TemplateParam是否与模板变量一致；PhoneNumber=%q SignName=%q TemplateCode=%s)",
			tea.StringValue(resp.Body.Code),
			tea.StringValue(resp.Body.Message),
			tea.StringValue(resp.Body.RequestId),
			pn, s.signName, s.templateCode)
	}
	zap.L().Debug("短信认证验证码已下发",
		zap.String("requestId", tea.StringValue(resp.Body.RequestId)))
	return nil
}

// VerifyCode 调用 CheckSmsVerifyCode；与本地 Redis 中存储的验证码无关。
func (s *Service) VerifyCode(ctx context.Context, phone, verifyCode string) (bool, error) {
	_ = ctx
	pn := normalizePhoneNumber(phone)
	req := &dypnsapi.CheckSmsVerifyCodeRequest{}
	req.SetPhoneNumber(pn).
		SetVerifyCode(strings.TrimSpace(verifyCode))

	resp, err := s.client.CheckSmsVerifyCode(req)
	if err != nil {
		// isv.ValidateFail 表示验证码错误或已过期，属于业务失败而非系统错误
		if sdkErr, ok := err.(*tea.SDKError); ok {
			if tea.StringValue(sdkErr.Code) == "isv.ValidateFail" {
				return false, nil
			}
		}
		return false, err
	}
	if resp == nil || resp.Body == nil {
		return false, fmt.Errorf("短信认证核验：响应为空")
	}
	if !tea.BoolValue(resp.Body.Success) || tea.StringValue(resp.Body.Code) != "OK" {
		return false, fmt.Errorf("短信认证核验接口错误 Code=%s Message=%s",
			tea.StringValue(resp.Body.Code),
			tea.StringValue(resp.Body.Message))
	}
	if resp.Body.Model == nil {
		return false, nil
	}
	return tea.StringValue(resp.Body.Model.VerifyResult) == "PASS", nil
}

// normalizePhoneNumber 转为短信认证接口常用格式：中国大陆 11 位手机号（无国家码）。
// 官方示例为 PhoneNumber: "13800138000"，与带 CountryCode 的 86 前缀长号不要混用。
func normalizePhoneNumber(phone string) string {
	p := strings.TrimSpace(phone)
	p = strings.ReplaceAll(p, " ", "")
	p = strings.TrimPrefix(p, "+")
	if strings.HasPrefix(p, "86") && len(p) == 13 {
		p = p[2:]
	}
	if len(p) == 11 && p[0] == '1' {
		return p
	}
	return p
}
