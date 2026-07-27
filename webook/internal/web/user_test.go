package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/service"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	"github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func TestEncrypt(t *testing.T) {
	// 测试加密
	_ = NewUserHandler(nil, nil, nil, nil)
	password := "TestPass123!$"
	// 加密
	encrypted, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("Encrypt failed: %v1", err)
	}
	// 对比加密后的密码是否与原始密码匹配
	// 只能通过加密后的数据进行对比
	err = bcrypt.CompareHashAndPassword(encrypted, []byte(password))
	assert.NoError(t, err)
}

func TestNil(t *testing.T) {
	testAssert(nil)
}

func testAssert(c any) {
	_, ok := c.(jwt.UserClaims)
	println(ok)
}

func TestUserHandler_SignUp(t *testing.T) {
	testCases := []struct {
		name string

		mock    func(ctrl *gomock.Controller) service.UserService
		reqBody string

		wantCode int
		wantBody string
	}{
		{
			name: "注册成功",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				userSvc.EXPECT().SignUp(gomock.Any(), domain.User{
					Email:    "123@qq.com",
					Password: "TestPass123!$",
				}).Return(nil)
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass123!$",
		"confirmPassword": "TestPass123!$"
}
`,
			wantCode: http.StatusOK,
			wantBody: "注册成功",
		},
		{
			name: "参数校验失败，bind失败",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass123!$",
}
`,
			wantCode: http.StatusBadRequest,
		},
		{
			name: "邮箱格式错误",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				return userSvc
			},
			reqBody: `
{
		"email": "123qq.com",
		"password": "TestPass123!$",
		"confirmPassword": "TestPass123!$"
}
`,
			wantCode: http.StatusOK,
			wantBody: "邮箱格式错误",
		},
		{
			name: "两次输入密码不一致",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass123!$",
		"confirmPassword": "TestPass123!$123"
}
`,
			wantCode: http.StatusOK,
			wantBody: "两次输入密码不一致",
		},
		{
			name: "密码格式错误",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass12..",
		"confirmPassword": "TestPass12.."
}
`,
			wantCode: http.StatusOK,
			wantBody: "密码格式错误,密码必须包含字母,数字和特殊字符,且长度至少为8位",
		},
		{
			name: "邮箱冲突",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误是代表200注册成功
				userSvc.EXPECT().SignUp(gomock.Any(), domain.User{
					Email:    "123@qq.com",
					Password: "TestPass123!$",
				}).Return(service.ErrUserDuplicateEmail)
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass123!$",
		"confirmPassword": "TestPass123!$"
}
`,
			wantCode: http.StatusOK,
			wantBody: "邮箱冲突",
		},
		{
			name: "系统异常",
			mock: func(ctrl *gomock.Controller) service.UserService {
				userSvc := svcmocks.NewMockUserService(ctrl)
				// 模拟SignUp方法，返回nil错误
				userSvc.EXPECT().SignUp(gomock.Any(), gomock.Any()).Return(errors.New("系统异常"))
				return userSvc
			},
			reqBody: `
{
		"email": "123@qq.com",
		"password": "TestPass123!$",
		"confirmPassword": "TestPass123!$"
}
`,
			wantCode: http.StatusOK,
			wantBody: "系统错误",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			// 测试代码
			//handler := NewUserHandler(nil, nil)
			//ctx := &gin.Context{}
			//handler.SignUp(ctx)
			server := gin.Default()
			// 不需要CodeSvc，用不上
			h := NewUserHandler(tc.mock(ctrl), nil, nil, nil)
			h.RegisterRoutes(server)
			req, err := http.NewRequest(http.MethodPost,
				"/users/signup", bytes.NewBuffer([]byte(tc.reqBody)))
			require.NoError(t, err)
			// 设置请求头，告诉服务器请求体是JSON格式
			req.Header.Set("Content-Type", "application/json")

			// 这里就可以正常使用req了
			resp := httptest.NewRecorder()
			// HTTP 请求进入Gin框架的入口
			// 这样调用的时候，Gin会处理请求并调用注册的路由处理函数
			// 并将处理结果写入resp
			server.ServeHTTP(resp, req)
			// 检查响应状态码是否为200
			assert.Equal(t, tc.wantCode, resp.Code)
			assert.Equal(t, tc.wantBody, resp.Body.String())

		})
	}
}

func TestMock(t *testing.T) {
	// 几个模拟调用使用的时候都要用上，不能多不能少，顺序不能乱
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	// 初始化Mock Service
	mockUserSvc := svcmocks.NewMockUserService(ctrl)
	mockUserSvc.EXPECT().SignUp(gomock.Any(), gomock.Any()).
		Return(errors.New("mock error"))
	err := mockUserSvc.SignUp(context.Background(), domain.User{
		Email: "123@qq.com",
	})
	t.Log(err)
}
