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

func TestUserService_FindOrCreate(t *testing.T) {
	testCases := []struct {
		name     string
		mock     func(ctrl *gomock.Controller) repository.UserRepository
		phone    string
		wantUser domain.User
		wantErr  error
	}{
		{
			name:  "老用户直接返回非零UID",
			phone: "13800138000",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByPhone(gomock.Any(), "13800138000").
					Return(domain.User{Id: 42, Phone: "13800138000", Nickname: "老用户"}, nil)
				return mockRepo
			},
			wantUser: domain.User{Id: 42, Phone: "13800138000", Nickname: "老用户"},
		},
		{
			name:  "新用户自动创建并返回",
			phone: "13900139000",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				gomock.InOrder(
					mockRepo.EXPECT().FindByPhone(gomock.Any(), "13900139000").
						Return(domain.User{}, repository.ErrUserNotFound),
					mockRepo.EXPECT().Create(gomock.Any(), domain.User{Phone: "13900139000"}).
						Return(nil),
					mockRepo.EXPECT().FindByPhone(gomock.Any(), "13900139000").
						Return(domain.User{Id: 99, Phone: "13900139000"}, nil),
				)
				return mockRepo
			},
			wantUser: domain.User{Id: 99, Phone: "13900139000"},
		},
		{
			name:  "数据库查询报错透传错误",
			phone: "13700137000",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByPhone(gomock.Any(), "13700137000").
					Return(domain.User{}, errors.New("db error"))
				return mockRepo
			},
			wantUser: domain.User{},
			wantErr:  errors.New("db error"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			svc := NewUserService(tc.mock(ctrl), &logger.NopLogger{})
			u, err := svc.FindOrCreate(context.Background(), tc.phone)
			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.wantUser, u)
		})
	}
}

func TestUserService_FindOrCreateByWechat(t *testing.T) {
	info := domain.WeChatInfo{OpenID: "wx-open-1", UnionID: "wx-union-1"}
	testCases := []struct {
		name     string
		mock     func(ctrl *gomock.Controller) repository.UserRepository
		wantUser domain.User
		wantErr  error
	}{
		{
			name: "已绑定微信老用户直接返回非零UID",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByWechat(gomock.Any(), "wx-open-1").
					Return(domain.User{Id: 77, WeChatInfo: info}, nil)
				return mockRepo
			},
			wantUser: domain.User{Id: 77, WeChatInfo: info},
		},
		{
			name: "未绑定微信新用户创建并返回",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				gomock.InOrder(
					mockRepo.EXPECT().FindByWechat(gomock.Any(), "wx-open-1").
						Return(domain.User{}, repository.ErrUserNotFound),
					mockRepo.EXPECT().Create(gomock.Any(), domain.User{WeChatInfo: info}).
						Return(nil),
					mockRepo.EXPECT().FindByWechat(gomock.Any(), "wx-open-1").
						Return(domain.User{Id: 88, WeChatInfo: info}, nil),
				)
				return mockRepo
			},
			wantUser: domain.User{Id: 88, WeChatInfo: info},
		},
		{
			name: "查询微信用户数据库报错",
			mock: func(ctrl *gomock.Controller) repository.UserRepository {
				mockRepo := repomocks.NewMockUserRepository(ctrl)
				mockRepo.EXPECT().FindByWechat(gomock.Any(), "wx-open-1").
					Return(domain.User{}, errors.New("db down"))
				return mockRepo
			},
			wantUser: domain.User{},
			wantErr:  errors.New("db down"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			svc := NewUserService(tc.mock(ctrl), &logger.NopLogger{})
			u, err := svc.FindOrCreateByWechat(context.Background(), info)
			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.wantUser, u)
		})
	}
}
