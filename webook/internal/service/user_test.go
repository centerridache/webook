package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository"
	repomocks "github.com/webook-project/webook/webook/internal/repository/mocks"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func Test_userService_login(t *testing.T) {
	now := time.Now()
	encryptedBytes, err := bcrypt.GenerateFromPassword([]byte("TestPass123!$"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	encryptedPwd := string(encryptedBytes)
	testCases := []struct {
		name string
		mock func(ctrl *gomock.Controller) repository.UserRepository

		// 输入
		ctx      context.Context
		email    string
		password string

		// 期望
		wantUser domain.User
		wantErr  error
	}{
		{
			name: "登录成功",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByEmail(gomock.Any(), "123@qq.com").
					Return(domain.User{
						Email:    "123@qq.com",
						Phone:    "13800138000",
						Password: encryptedPwd,
						Ctime:    now,
					}, nil)
				return mockRepo
			},
			email:    "123@qq.com",
			password: "TestPass123!$",

			wantUser: domain.User{
				Email:    "123@qq.com",
				Phone:    "13800138000",
				Password: encryptedPwd,
				Ctime:    now,
			},
			wantErr: nil,
		},
		{
			name: "用户不存在",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByEmail(gomock.Any(), "123@qq.com").
					Return(domain.User{}, repository.ErrUserNotFound)
				return mockRepo
			},
			email:    "123@qq.com",
			password: "TestPass123!$",

			wantUser: domain.User{},
			wantErr:  ErrInvalidUserOrPassword,
		},
		{
			name: "DB错误",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByEmail(gomock.Any(), "123@qq.com").
					Return(domain.User{}, errors.New("db error"))
				return mockRepo
			},
			email:    "123@qq.com",
			password: "TestPass123!$",

			wantUser: domain.User{},
			wantErr:  errors.New("db error"),
		},
		{
			name: "密码错误",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByEmail(gomock.Any(), "123@qq.com").
					Return(domain.User{
						Email:    "123@qq.com",
						Phone:    "13800138000",
						Password: encryptedPwd,
						Ctime:    now,
					}, nil)
				return mockRepo
			},
			email:    "123@qq.com",
			password: "TestPass123!$..",

			wantUser: domain.User{},
			wantErr:  ErrInvalidUserOrPassword,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			svc := NewUserService(tc.mock(ctrl), &logger.NopLogger{})
			u, err := svc.Login(tc.ctx, tc.email, tc.password)
			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.wantUser, u)
		})
	}
}

func TestEncrypted(t *testing.T) {
	res, err := bcrypt.GenerateFromPassword([]byte("TestPass123!$"), bcrypt.DefaultCost)
	if err == nil {
		t.Log(string(res))
	}
}
