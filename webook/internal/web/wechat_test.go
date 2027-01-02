package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	svcmocks "github.com/webook-project/webook/webook/internal/service/mocks"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"go.uber.org/mock/gomock"
)

type stubWechatSvc struct {
	info domain.WeChatInfo
	err  error
}

func (s *stubWechatSvc) AuthURL(context.Context, string) (string, error) {
	return "https://open.weixin.qq.com/test", nil
}

func (s *stubWechatSvc) VerifyCode(context.Context, string) (domain.WeChatInfo, error) {
	return s.info, s.err
}

func TestOAuth2WechatHandler_ProdRequiresStateKey(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("WEBOOK_ENV", "prod")
	t.Setenv("WECHAT_STATE_KEY", "")

	assert.Panics(t, func() {
		_ = NewOAuth2WechatHandler(&stubWechatSvc{}, nil, nil)
	})

	t.Setenv("WECHAT_STATE_KEY", "prod-wechat-state-secret")
	assert.NotPanics(t, func() {
		h := NewOAuth2WechatHandler(&stubWechatSvc{}, nil, nil)
		assert.True(t, h.cookieSecure)
	})
}

func TestOAuth2WechatHandler_Callback_ClearsCookieAndChecksHMACAlg(t *testing.T) {
	gin.SetMode(gin.TestMode)
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("WEBOOK_ENV", "dev")
	t.Setenv("WECHAT_STATE_KEY", "test-state-secret")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	userSvc := svcmocks.NewMockUserService(ctrl)
	userSvc.EXPECT().FindOrCreateByWechat(gomock.Any(), domain.WeChatInfo{OpenID: "wx-1"}).
		Return(domain.User{Id: 50}, nil)

	jwtHdl := ijwt.NewRedisJWTHandler(nil)
	h := NewOAuth2WechatHandler(&stubWechatSvc{info: domain.WeChatInfo{OpenID: "wx-1"}}, userSvc, jwtHdl)

	server := gin.New()
	h.RegisterRoutes(server)

	// 1. Valid HS256 state cookie succeeds and clears cookie (MaxAge=-1)
	validTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, StateClaims{
		State: "st-1",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}).SignedString([]byte("test-state-secret"))
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/oauth2/wechat/callback?code=c1&state=st-1", nil)
	req.AddCookie(&http.Cookie{Name: "jwt-state", Value: validTok})
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)
	assert.NotEmpty(t, resp.Header().Get("x-jwt-token"))

	var cleared bool
	for _, ck := range resp.Result().Cookies() {
		if ck.Name == "jwt-state" && ck.MaxAge < 0 {
			cleared = true
		}
	}
	assert.True(t, cleared, "Callback must clear jwt-state cookie")

	// 2. alg=none token must be rejected
	noneTok, err := jwt.NewWithClaims(jwt.SigningMethodNone, StateClaims{
		State: "st-none",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	req2 := httptest.NewRequest(http.MethodGet, "/oauth2/wechat/callback?code=c1&state=st-none", nil)
	req2.AddCookie(&http.Cookie{Name: "jwt-state", Value: noneTok})
	resp2 := httptest.NewRecorder()
	server.ServeHTTP(resp2, req2)
	require.Equal(t, http.StatusOK, resp2.Code)
	assert.Empty(t, resp2.Header().Get("x-jwt-token"))
	assert.Contains(t, resp2.Body.String(), "登录失败")
}
