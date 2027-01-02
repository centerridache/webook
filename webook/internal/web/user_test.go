package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/service"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	"github.com/webook-project/webook/webook/internal/web/jwt"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func TestEncrypt(t *testing.T) {
	_ = NewUserHandler(nil, nil, nil, nil)
	password := "TestPass123!$"
	encrypted, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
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

func TestUserHandler_LegacySignUpRouteRemoved(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := gin.New()
	h := NewUserHandler(nil, nil, nil, nil)
	h.RegisterRoutes(server)

	req := httptest.NewRequest(http.MethodPost, "/users/signup", bytes.NewBufferString(`{"email":"a@b.com","password":"TestPass123!$","confirmPassword":"TestPass123!$"}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusNotFound, resp.Code)
}

func TestUserHandler_SendRegisterCode_NormalizeAndRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("邮箱自动去空格转小写并发送成功", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		codeSvc := svcmocks.NewMockCodeService(ctrl)
		codeSvc.EXPECT().SendRegistrationCode(gomock.Any(), "alice@example.com", true).Return(nil)

		server := gin.New()
		NewUserHandler(nil, codeSvc, nil, nil).RegisterRoutes(server)

		req := httptest.NewRequest(http.MethodPost, "/users/register/code/send", bytes.NewBufferString(`{"account":"  Alice@Example.COM  "}`))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)

		var res Result
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
		assert.Equal(t, 0, res.Code)
	})

	t.Run("发送过频返回 Code=4", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		codeSvc := svcmocks.NewMockCodeService(ctrl)
		codeSvc.EXPECT().SendRegistrationCode(gomock.Any(), "13800138000", false).Return(service.ErrCodeSendTooMany)

		server := gin.New()
		NewUserHandler(nil, codeSvc, nil, nil).RegisterRoutes(server)

		req := httptest.NewRequest(http.MethodPost, "/users/register/code/send", bytes.NewBufferString(`{"account":" 13800138000 "}`))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)

		var res Result
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
		assert.Equal(t, 4, res.Code)
	})
}

func TestUserHandler_SendLoginSMSCode_PhoneValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	codeSvc := svcmocks.NewMockCodeService(ctrl)
	server := gin.New()
	NewUserHandler(nil, codeSvc, nil, nil).RegisterRoutes(server)

	for _, bad := range []string{"", "12345", "abc13800138000", "23800138000"} {
		body, _ := json.Marshal(map[string]string{"phone": bad})
		req := httptest.NewRequest(http.MethodPost, "/users/login_sms/code/send", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)
		var res Result
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
		assert.Equal(t, 4, res.Code, "phone=%q should be rejected with Code=4", bad)
	}
}

func TestUserHandler_LoginSMSAndEmail_VerifyTooManyTimes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("LoginSMS 验证次数过多返回 Code=4", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		codeSvc := svcmocks.NewMockCodeService(ctrl)
		codeSvc.EXPECT().Verify(gomock.Any(), biz, "13800138000", "123456").
			Return(false, service.ErrCodeVerifyTooManyTimes)

		server := gin.New()
		NewUserHandler(nil, codeSvc, nil, nil).RegisterRoutes(server)

		req := httptest.NewRequest(http.MethodPost, "/users/login_sms", bytes.NewBufferString(`{"phone":"13800138000","code":"123456"}`))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)

		var res Result
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
		assert.Equal(t, 4, res.Code)
	})

	t.Run("LoginEmail 验证次数过多返回 Code=4", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		codeSvc := svcmocks.NewMockCodeService(ctrl)
		codeSvc.EXPECT().VerifyLoginEmailCode(gomock.Any(), "alice@example.com", "123456").
			Return(false, service.ErrCodeVerifyTooManyTimes)

		server := gin.New()
		NewUserHandler(nil, codeSvc, nil, nil).RegisterRoutes(server)

		req := httptest.NewRequest(http.MethodPost, "/users/login_email", bytes.NewBufferString(`{"email":" Alice@Example.com ","code":"123456"}`))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)

		var res Result
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &res))
		assert.Equal(t, 4, res.Code)
	})
}

func TestMock(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockUserSvc := svcmocks.NewMockUserService(ctrl)
	mockUserSvc.EXPECT().SignUp(gomock.Any(), gomock.Any()).
		Return(errors.New("mock error"))
	err := mockUserSvc.SignUp(context.Background(), domain.User{
		Email: "123@qq.com",
	})
	t.Log(err)
}
