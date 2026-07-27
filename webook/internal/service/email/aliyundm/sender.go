// Package aliyundm 封装阿里云邮件推送（DirectMail）SingleSendMail，供注册等业务调用。
package aliyundm

import (
	"context"
	"fmt"

	dm "github.com/alibabacloud-go/dm-20151123/v2/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/dara"
	credential "github.com/aliyun/credentials-go/credentials"
)

// NewClientFromCredential 与官方示例一致：凭据链（环境变量 ALIBABA_CLOUD_* 等）。
// Endpoint 默认 dm.aliyuncs.com。
func NewClientFromCredential() (*dm.Client, error) {
	cred, err := credential.NewCredential(nil)
	if err != nil {
		return nil, err
	}
	cfg := &openapi.Config{
		Credential: cred,
		Endpoint:   dara.String("dm.aliyuncs.com"),
	}
	return dm.NewClient(cfg)
}

// SingleSendMail 发送单封邮件（控制台已配置的发信地址 AccountName → 收件人 ToAddress）。
func SingleSendMail(ctx context.Context, client *dm.Client, accountName, toAddress, subject, htmlBody, textBody string) (*dm.SingleSendMailResponse, error) {
	_ = ctx
	req := &dm.SingleSendMailRequest{}
	req.SetAccountName(accountName).
		SetReplyToAddress(false).
		SetAddressType(1).
		SetToAddress(toAddress).
		SetSubject(subject).
		SetHtmlBody(htmlBody).
		SetTextBody(textBody)
	runtime := &dara.RuntimeOptions{}
	resp, err := client.SingleSendMailWithOptions(req, runtime)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("dm: 响应为空")
	}
	return resp, nil
}
