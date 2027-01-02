package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/service/email/aliyundm"
	"github.com/webook-project/webook/webook/internal/service/sms"
	"github.com/webook-project/webook/webook/internal/service/sms/dypnsauth"
	"go.uber.org/zap"
)

// codeTplId：未启用短信认证时生效——腾讯云为数字模板 ID；阿里云普通短信为 SMS_ 模板 CODE。
// 启用阿里云短信认证（ALIYUN_DYPNS_*）时走 SendSmsVerifyCode，不使用本常量。
// TODO 按实际供应商修改
const codeTplId = "1876566"

// bizRegister 统一注册场景：邮箱走 Redis 验证码；手机号走短信认证或模板短信。
const bizRegister = "register"

// bizLoginEmail 邮箱验证码登录：仅存 Redis + 可选邮件发送（与注册邮件共用模板）。
const bizLoginEmail = "login_email"

var (
	ErrCodeVerifyTooManyTimes = repository.ErrCodeVerifyTooManyTimes
	ErrCodeSendTooMany        = repository.ErrCodeSendTooMany
)

type CodeService interface {
	Send(ctx context.Context,
		biz string, // 业务场景
		//code string,
		phone string) error
	Verify(ctx context.Context,
		biz string, // 业务场景
		phone string,
		inputCode string) (bool, error)
	// SendRegistrationCode 邮箱：本地生成码写入 Redis，并在日志中打印（需接邮件服务才生产可用）；手机：同登录短信。
	SendRegistrationCode(ctx context.Context, account string, isEmail bool) error
	// VerifyRegistrationCode 邮箱：Redis 比对；手机：短信认证云端核验。
	VerifyRegistrationCode(ctx context.Context, account string, inputCode string, isEmail bool) (bool, error)
	// SendLoginEmailCode 向已注册邮箱发送登录验证码（Redis + 可选邮件；未配置邮件时打日志）。
	SendLoginEmailCode(ctx context.Context, email string) error
	// VerifyLoginEmailCode 校验邮箱登录验证码。
	VerifyLoginEmailCode(ctx context.Context, email, inputCode string) (bool, error)
}

type CodeServiceStruct struct {
	repo      repository.CodeRepository
	smsSvc    sms.Service
	smsAuth   *dypnsauth.Service
	regMailer *aliyundm.Mailer // 可选；nil 时邮箱验证码仅日志
}

// NewCodeService smsAuth 非空时：发码走阿里云短信认证（验证码由云端生成），校验走 CheckSmsVerifyCode；
// 仍会用 Redis 做发送间隔限制（占位存储）。smsAuth 为空时保持原逻辑：本地生成验证码 + smsSvc 发送模板短信 + Redis 校验。
func NewCodeService(repo repository.CodeRepository,
	smsSvc sms.Service, smsAuth *dypnsauth.Service, regMailer *aliyundm.Mailer) CodeService {
	return &CodeServiceStruct{
		repo:      repo,
		smsSvc:    smsSvc,
		smsAuth:   smsAuth,
		regMailer: regMailer,
	}
}

func (svc *CodeServiceStruct) Send(ctx context.Context,
	biz string, // 业务场景
	//code string,
	phone string) error {
	if svc.smsAuth != nil {
		if err := svc.repo.Store(ctx, biz, phone, "_dypns_"); err != nil {
			return err
		}
		return svc.smsAuth.SendAuthCode(ctx, phone)
	}
	code := svc.generateCode()
	err := svc.repo.Store(ctx, biz, phone, code)
	if err != nil {
		return err
	}
	err = svc.smsSvc.Send(ctx, codeTplId, []string{code}, phone)
	if err != nil {
		return err
	}
	return nil
}

func (svc *CodeServiceStruct) Verify(ctx context.Context,
	biz string, // 业务场景
	phone string,
	inputCode string) (bool, error) {
	if svc.smsAuth != nil {
		_ = biz
		return svc.smsAuth.VerifyCode(ctx, phone, inputCode)
	}
	return svc.repo.Verify(ctx, biz, phone, inputCode)

}

func (svc *CodeServiceStruct) generateCode() string {
	// 生成验证码,六位数字，从0到999999（使用加密安全随机源）
	num, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(fmt.Errorf("failed to generate secure code: %w", err))
	}
	// 不足6位，补0
	return fmt.Sprintf("%06d", num.Int64())
}

func (svc *CodeServiceStruct) SendRegistrationCode(ctx context.Context, account string, isEmail bool) error {
	if isEmail {
		code := svc.generateCode()
		if err := svc.repo.Store(ctx, bizRegister, account, code); err != nil {
			return err
		}
		if svc.regMailer != nil {
			if err := svc.regMailer.SendRegistrationVerify(ctx, account, code); err != nil {
				return err
			}
			zap.L().Debug("邮箱注册验证码已发送", zap.String("email", account))
			return nil
		}
		zap.L().Warn("邮箱注册验证码（未配置 ALIYUN_DM_ACCOUNT_NAME，仅日志）",
			zap.String("email", account), zap.String("code", code))
		return nil
	}
	return svc.Send(ctx, bizRegister, account)
}

func (svc *CodeServiceStruct) VerifyRegistrationCode(ctx context.Context, account string, inputCode string, isEmail bool) (bool, error) {
	if isEmail {
		return svc.repo.Verify(ctx, bizRegister, account, inputCode)
	}
	if svc.smsAuth != nil {
		return svc.smsAuth.VerifyCode(ctx, account, inputCode)
	}
	return svc.repo.Verify(ctx, bizRegister, account, inputCode)
}

func (svc *CodeServiceStruct) SendLoginEmailCode(ctx context.Context, email string) error {
	code := svc.generateCode()
	if err := svc.repo.Store(ctx, bizLoginEmail, email, code); err != nil {
		return err
	}
	if svc.regMailer != nil {
		if err := svc.regMailer.SendRegistrationVerify(ctx, email, code); err != nil {
			return err
		}
		zap.L().Debug("邮箱登录验证码已发送", zap.String("email", email))
		return nil
	}
	zap.L().Warn("邮箱登录验证码（未配置 ALIYUN_DM_ACCOUNT_NAME，仅日志）",
		zap.String("email", email), zap.String("code", code))
	return nil
}

func (svc *CodeServiceStruct) VerifyLoginEmailCode(ctx context.Context, email, inputCode string) (bool, error) {
	return svc.repo.Verify(ctx, bizLoginEmail, email, inputCode)
}

//func (svc *CodeServiceStruct) VerifyV1(ctx context.Context,
//	biz string, // 业务场景
//	inputCode string) error {
//
//}
