package auth

import (
	"context"

	"github.com/webook-project/webook/webook/internal/service/sms"
	"github.com/golang-jwt/jwt/v5"
)

type SMSService struct {
	key string
	svc sms.Service
}

// Send 发送，biz必须是线下申请的代表业务方的token
func (s *SMSService) Send(ctx context.Context,
	biz string, args []string, numbers ...string) error {
	var tc Claims
	// 解析成功，说明是对应的业务方
	// 没有error 说明是我发的
	_, err := jwt.ParseWithClaims(biz, &tc, func(token *jwt.Token) (interface{}, error) {
		return s.key, nil
	})
	if err != nil {
		return err
	}

	return s.svc.Send(ctx, tc.Tpl, args, numbers...)
}

type Claims struct {
	jwt.RegisteredClaims
	Tpl string
}
