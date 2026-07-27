package ioc

import (
	"os"
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dypnsapi "github.com/alibabacloud-go/dypnsapi-20170525/v3/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/webook-project/webook/webook/internal/service/sms"
	"github.com/webook-project/webook/webook/internal/service/sms/aliyun"
	"github.com/webook-project/webook/webook/internal/service/sms/dypnsauth"
	"github.com/webook-project/webook/webook/internal/service/sms/memory"
	"go.uber.org/zap"
)

// 本地开发占位；生产请通过环境变量配置，勿将真实密钥提交到 Git。
const (
	defaultDypnsAKID     = ""
	defaultDypnsAKSecret = ""
	defaultDypnsSign     = "你的短信签名"
	defaultDypnsTplCode  = "SMS_000000"
	defaultDypnsTplParam = `{"code":"##code##","min":"5"}`
	defaultDypnsEndpoint = "dypnsapi.aliyuncs.com"
)

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// InitSmsAuthService 优先读环境变量；未配置 AK 时返回 nil，回退到内存短信。
func InitSmsAuthService() *dypnsauth.Service {
	akID := envOrDefault("ALIBABA_CLOUD_ACCESS_KEY_ID", envOrDefault("ALIYUN_ACCESS_KEY_ID", defaultDypnsAKID))
	akSecret := envOrDefault("ALIBABA_CLOUD_ACCESS_KEY_SECRET", envOrDefault("ALIYUN_ACCESS_KEY_SECRET", defaultDypnsAKSecret))
	if akID == "" || akSecret == "" {
		zap.L().Info("短信认证未配置（无 AccessKey），使用内存短信通道")
		return nil
	}
	sign := envOrDefault("ALIYUN_DYPNS_SIGN_NAME", defaultDypnsSign)
	tpl := envOrDefault("ALIYUN_DYPNS_TEMPLATE_CODE", defaultDypnsTplCode)
	param := envOrDefault("ALIYUN_DYPNS_TEMPLATE_PARAM", defaultDypnsTplParam)
	endpoint := envOrDefault("ALIYUN_DYPNS_ENDPOINT", defaultDypnsEndpoint)

	cfg := &openapi.Config{
		AccessKeyId:     tea.String(akID),
		AccessKeySecret: tea.String(akSecret),
		Endpoint:        tea.String(endpoint),
	}
	client, err := dypnsapi.NewClient(cfg)
	if err != nil {
		zap.L().Error("短信认证（Dypns）Client 创建失败", zap.Error(err))
		return nil
	}
	svc := dypnsauth.NewService(client, sign, tpl, param, 6, 300, 60)
	zap.L().Info("短信认证已就绪：SendSmsVerifyCode / CheckSmsVerifyCode",
		zap.String("sign", sign), zap.String("tpl", tpl))
	return svc
}

// InitSMSService 普通模板短信（非短信认证）。若已启用短信认证，此处仅返回内存实现（验证码不经过本接口）。
// 否则：优先阿里云 SendSms，再回退内存。
func InitSMSService(smsAuth *dypnsauth.Service) sms.Service {
	if smsAuth != nil {
		return memory.NewService()
	}
	if svc, ok, err := aliyun.TryNewFromEnv(); ok {
		if err != nil {
			zap.L().Error("阿里云短信初始化失败，回退到内存实现", zap.Error(err))
			return memory.NewService()
		}
		zap.L().Info("短信通道：阿里云 SendSms")
		return svc
	}
	zap.L().Info("短信通道：内存（未配置短信认证或 ALIBABA_CLOUD_ACCESS_KEY_ID 等）")
	return memory.NewService()
}
