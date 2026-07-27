package ioc

import (
	"os"
	"strings"

	"github.com/webook-project/webook/webook/internal/service/email/aliyundm"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// registrationDMAccount 发信地址：优先环境变量（便于容器/CI），否则读 viper（便于 GoLand 本地用 dev.yaml）。
func registrationDMAccount() string {
	if a := strings.TrimSpace(os.Getenv("ALIYUN_DM_ACCOUNT_NAME")); a != "" {
		return a
	}
	return strings.TrimSpace(viper.GetString("aliyun.dm.account_name"))
}

// InitRegistrationMailer 邮箱注册验证码（DirectMail）。发信地址：ALIYUN_DM_ACCOUNT_NAME 或 config 里 aliyun.dm.account_name。
// 未配置时返回 nil，CodeService 仍会把验证码写入 Redis 并打日志。
func InitRegistrationMailer() *aliyundm.Mailer {
	account := registrationDMAccount()
	m, err := aliyundm.NewMailer(account)
	if err != nil {
		zap.L().Warn("阿里云邮件推送未就绪（凭据或网络）", zap.Error(err))
		return nil
	}
	if m == nil {
		zap.L().Info("邮箱 DirectMail 未启用：发信地址为空。请设置 ALIYUN_DM_ACCOUNT_NAME，或在 config/dev.yaml 配置 aliyun.dm.account_name；若已在系统环境变量里配置，请在 GoLand Run Configuration → Environment variables 中同步添加（调试进程默认不继承未勾选的环境）")
		return nil
	}
	zap.L().Info("邮箱注册：DirectMail 已启用", zap.String("from", account))
	return m
}
