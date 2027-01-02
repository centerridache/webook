package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	userevt "github.com/webook-project/webook/webook/internal/events/user"
	"github.com/webook-project/webook/webook/internal/repository"
	repomocks "github.com/webook-project/webook/webook/internal/repository/mocks"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

type captureUserSyncProducer struct {
	ch          chan userevt.SyncUserEvent
	hasDeadline chan bool
	err         error
}

func newCaptureUserSyncProducer() *captureUserSyncProducer {
	return &captureUserSyncProducer{
		ch:          make(chan userevt.SyncUserEvent, 4),
		hasDeadline: make(chan bool, 4),
	}
}

func (p *captureUserSyncProducer) ProduceSyncUserEvent(ctx context.Context, evt userevt.SyncUserEvent) error {
	_, ok := ctx.Deadline()
	p.hasDeadline <- ok
	p.ch <- evt
	return p.err
}

func TestUserService_SearchSyncProducerEvents(t *testing.T) {
	t.Run("SignUp resolves ID and emits async even when request ctx cancels", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		repo := repomocks.NewMockUserRepository(ctrl)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
		repo.EXPECT().FindByEmail(gomock.Any(), "new@example.com").
			Return(domain.User{Id: 10, Email: "new@example.com", Nickname: "Newbie"}, nil)

		svc := NewUserService(repo, &logger.NopLogger{}).(*UserServiceStruct)
		prod := newCaptureUserSyncProducer()
		svc.SetSearchSyncProducer(prod)

		reqCtx, cancel := context.WithCancel(context.Background())
		err := svc.SignUp(reqCtx, domain.User{Email: "new@example.com", Password: "Password123!", Nickname: "Newbie"})
		cancel() // cancel immediately after return; async emission must still succeed
		require.NoError(t, err)

		select {
		case evt := <-prod.ch:
			assert.Equal(t, userevt.SyncUserEvent{Id: 10, Email: "new@example.com", Nickname: "Newbie"}, evt)
			assert.True(t, <-prod.hasDeadline)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for SignUp sync user event")
		}
	})

	t.Run("CompleteRegistration emits for new email user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		repo := repomocks.NewMockUserRepository(ctrl)
		gomock.InOrder(
			repo.EXPECT().FindByEmail(gomock.Any(), "reg@example.com").Return(domain.User{}, repository.ErrUserNotFound),
			repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil),
			repo.EXPECT().FindByEmail(gomock.Any(), "reg@example.com").Return(domain.User{Id: 21, Email: "reg@example.com"}, nil),
		)

		svc := NewUserService(repo, &logger.NopLogger{}).(*UserServiceStruct)
		prod := newCaptureUserSyncProducer()
		svc.SetSearchSyncProducer(prod)

		u, err := svc.CompleteRegistration(context.Background(), "reg@example.com", true, "Pass123!")
		require.NoError(t, err)
		assert.Equal(t, int64(21), u.Id)

		select {
		case evt := <-prod.ch:
			assert.Equal(t, userevt.SyncUserEvent{Id: 21, Email: "reg@example.com"}, evt)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for CompleteRegistration sync event")
		}
	})

	t.Run("Edit hydrates email/phone and emits updated nickname", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		repo := repomocks.NewMockUserRepository(ctrl)
		repo.EXPECT().UpdateById(gomock.Any(), domain.User{Id: 33, Nickname: "UpdatedNick"}).Return(nil)
		repo.EXPECT().FindById(gomock.Any(), int64(33)).
			Return(domain.User{Id: 33, Email: "u33@example.com", Phone: "13900000033", Nickname: "UpdatedNick"}, nil)

		svc := NewUserService(repo, &logger.NopLogger{}).(*UserServiceStruct)
		prod := newCaptureUserSyncProducer()
		svc.SetSearchSyncProducer(prod)

		require.NoError(t, svc.Edit(context.Background(), domain.User{Id: 33, Nickname: "UpdatedNick"}))

		select {
		case evt := <-prod.ch:
			assert.Equal(t, userevt.SyncUserEvent{
				Id:       33,
				Email:    "u33@example.com",
				Phone:    "13900000033",
				Nickname: "UpdatedNick",
			}, evt)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Edit sync event")
		}
	})

	t.Run("FindOrCreate emits only for new user and not existing user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		repo := repomocks.NewMockUserRepository(ctrl)
		gomock.InOrder(
			repo.EXPECT().FindByPhone(gomock.Any(), "13800000001").Return(domain.User{Id: 50, Phone: "13800000001"}, nil),
			repo.EXPECT().FindByPhone(gomock.Any(), "13800000002").Return(domain.User{}, repository.ErrUserNotFound),
			repo.EXPECT().Create(gomock.Any(), domain.User{Phone: "13800000002"}).Return(nil),
			repo.EXPECT().FindByPhone(gomock.Any(), "13800000002").Return(domain.User{Id: 51, Phone: "13800000002"}, nil),
		)

		svc := NewUserService(repo, &logger.NopLogger{}).(*UserServiceStruct)
		prod := newCaptureUserSyncProducer()
		svc.SetSearchSyncProducer(prod)

		existing, err := svc.FindOrCreate(context.Background(), "13800000001")
		require.NoError(t, err)
		assert.Equal(t, int64(50), existing.Id)
		select {
		case evt := <-prod.ch:
			t.Fatalf("unexpected sync event for existing user: %+v", evt)
		case <-time.After(50 * time.Millisecond):
		}

		created, err := svc.FindOrCreate(context.Background(), "13800000002")
		require.NoError(t, err)
		assert.Equal(t, int64(51), created.Id)
		select {
		case evt := <-prod.ch:
			assert.Equal(t, userevt.SyncUserEvent{Id: 51, Phone: "13800000002"}, evt)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for FindOrCreate new user sync event")
		}
	})

	t.Run("FindOrCreateByWechat emits only for new user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		info := domain.WeChatInfo{OpenID: "wx-sync-1", UnionID: "wx-u-1"}
		repo := repomocks.NewMockUserRepository(ctrl)
		gomock.InOrder(
			repo.EXPECT().FindByWechat(gomock.Any(), "wx-sync-1").Return(domain.User{}, repository.ErrUserNotFound),
			repo.EXPECT().Create(gomock.Any(), domain.User{WeChatInfo: info}).Return(nil),
			repo.EXPECT().FindByWechat(gomock.Any(), "wx-sync-1").Return(domain.User{Id: 66, WeChatInfo: info, Nickname: "WXUser"}, nil),
		)

		svc := NewUserService(repo, &logger.NopLogger{}).(*UserServiceStruct)
		prod := newCaptureUserSyncProducer()
		svc.SetSearchSyncProducer(prod)

		u, err := svc.FindOrCreateByWechat(context.Background(), info)
		require.NoError(t, err)
		assert.Equal(t, int64(66), u.Id)

		select {
		case evt := <-prod.ch:
			assert.Equal(t, userevt.SyncUserEvent{Id: 66, Nickname: "WXUser"}, evt)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for FindOrCreateByWechat sync event")
		}
	})
}
