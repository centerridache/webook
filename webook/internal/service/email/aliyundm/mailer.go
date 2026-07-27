package aliyundm

import (
	"context"
	"os"
	"strconv"
	"strings"

	dm "github.com/alibabacloud-go/dm-20151123/v2/client"
)

// Mailer 注册验证码：控制台发信地址 + DirectMail。
type Mailer struct {
	client      *dm.Client
	accountName string
	appName     string
	validMins   int
}

// NewMailer 使用控制台发信地址 accountName（完整邮箱）。为空时返回 (nil, nil)；凭据失败返回 error。
func NewMailer(accountName string) (*Mailer, error) {
	account := strings.TrimSpace(accountName)
	if account == "" {
		return nil, nil
	}
	c, err := NewClientFromCredential()
	if err != nil {
		return nil, err
	}
	app := strings.TrimSpace(os.Getenv("ALIYUN_DM_APP_NAME"))
	if app == "" {
		app = defaultAppName
	}
	mins := 10
	if v := strings.TrimSpace(os.Getenv("ALIYUN_DM_CODE_VALID_MINUTES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			mins = n
		}
	}
	return &Mailer{
		client:      c,
		accountName: account,
		appName:     app,
		validMins:   mins,
	}, nil
}

// TryNewMailerFromEnv 仅从环境变量 ALIYUN_DM_ACCOUNT_NAME 读取发信地址。
func TryNewMailerFromEnv() (*Mailer, error) {
	return NewMailer(os.Getenv("ALIYUN_DM_ACCOUNT_NAME"))
}

// SendRegistrationVerify 发送注册验证码邮件（HTML + 纯文本）。
func (m *Mailer) SendRegistrationVerify(ctx context.Context, toEmail, code string) error {
	if m == nil {
		return nil
	}
	subject := VerifyCodeMailSubject(m.appName)
	html := VerifyCodeMailHTML(m.appName, toEmail, code, m.validMins)
	text := VerifyCodeMailText(m.appName, toEmail, code, m.validMins)
	_, err := SingleSendMail(ctx, m.client, m.accountName, toEmail, subject, html, text)
	return err
}
