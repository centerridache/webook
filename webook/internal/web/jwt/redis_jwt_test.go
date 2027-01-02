package jwt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/repository/cache/redismocks"
	"go.uber.org/mock/gomock"
)

func TestNewRedisJWTHandler_ProdFailClosed(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("WEBOOK_ENV", "prod")
	t.Setenv("WEBOOK_JWT_AT_KEY", "")
	t.Setenv("WEBOOK_JWT_RT_KEY", "")

	assert.Panics(t, func() {
		_ = NewRedisJWTHandler(nil)
	})

	t.Setenv("WEBOOK_JWT_AT_KEY", "prod-access-secret-value")
	t.Setenv("WEBOOK_JWT_RT_KEY", "prod-refresh-secret-value")
	assert.NotPanics(t, func() {
		h := NewRedisJWTHandler(nil)
		require.NotNil(t, h)
	})
}

func TestRedisJWTHandler_TokenRoundTrip(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("WEBOOK_ENV", "dev")

	h := NewRedisJWTHandler(nil)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/users/login", nil)
	req.Header.Set("User-Agent", "WeBook-Test/1.0")
	ctx.Request = req

	require.NoError(t, h.SetLoginToken(ctx, 123))
	at := rec.Header().Get("x-jwt-token")
	rt := rec.Header().Get("x-refresh-token")
	require.NotEmpty(t, at)
	require.NotEmpty(t, rt)

	uc, err := h.ParseAccessToken(at)
	require.NoError(t, err)
	assert.Equal(t, int64(123), uc.Id)
	assert.Equal(t, "WeBook-Test/1.0", uc.UserAgent)
	assert.NotEmpty(t, uc.Ssid)

	rc, err := h.ParseRefreshToken(rt)
	require.NoError(t, err)
	assert.Equal(t, int64(123), rc.Uid)
	assert.Equal(t, uc.Ssid, rc.Ssid)

	// Access token must not parse as refresh token (separate signing secrets)
	_, err = h.ParseRefreshToken(at)
	assert.Error(t, err)
}

func TestRedisJWTHandler_RotateTokens_AtomicSetNX(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("WEBOOK_ENV", "dev")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	first := redis.NewBoolCmd(context.Background())
	first.SetVal(true)
	second := redis.NewBoolCmd(context.Background())
	second.SetVal(false)

	gomock.InOrder(
		cmd.EXPECT().SetNX(gomock.Any(), "users:ssid:ssid-old", "rotated", gomock.Any()).Return(first),
		cmd.EXPECT().SetNX(gomock.Any(), "users:ssid:ssid-old", "rotated", gomock.Any()).Return(second),
	)

	h := NewRedisJWTHandler(cmd)

	// First concurrent refresh wins SetNX and mints tokens
	rec1 := httptest.NewRecorder()
	ctx1, _ := gin.CreateTestContext(rec1)
	ctx1.Request = httptest.NewRequest(http.MethodPost, "/users/refresh_token", nil)
	require.NoError(t, h.RotateTokens(ctx1, 10, "ssid-old"))
	assert.NotEmpty(t, rec1.Header().Get("x-jwt-token"))
	assert.NotEmpty(t, rec1.Header().Get("x-refresh-token"))

	// Second concurrent refresh loses SetNX and must NOT mint tokens
	rec2 := httptest.NewRecorder()
	ctx2, _ := gin.CreateTestContext(rec2)
	ctx2.Request = httptest.NewRequest(http.MethodPost, "/users/refresh_token", nil)
	err := h.RotateTokens(ctx2, 10, "ssid-old")
	require.Error(t, err)
	assert.Empty(t, rec2.Header().Get("x-jwt-token"))
	assert.Empty(t, rec2.Header().Get("x-refresh-token"))

	// Empty ssid must be rejected
	err = h.RotateTokens(ctx2, 10, "")
	assert.Error(t, err)
}
