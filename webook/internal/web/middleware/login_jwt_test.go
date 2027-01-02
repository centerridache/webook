package middleware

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
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"go.uber.org/mock/gomock"
)

func mintTestToken(t *testing.T, h ijwt.Handler, uid int64, ua string) (string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("User-Agent", ua)
	ctx.Request = req
	require.NoError(t, h.SetLoginToken(ctx, uid))
	token := rec.Header().Get("x-jwt-token")
	claims, err := h.ParseAccessToken(token)
	require.NoError(t, err)
	return token, claims.Ssid
}

func TestLoginJWTMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("WEBOOK_ENV", "dev")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	cmd := redismocks.NewMockCmdable(ctrl)
	h := ijwt.NewRedisJWTHandler(cmd)

	validToken, validSsid := mintTestToken(t, h, 42, "TestUA/1.0")
	revokedToken, revokedSsid := mintTestToken(t, h, 42, "TestUA/1.0")
	zeroUIDToken, _ := mintTestToken(t, h, 0, "TestUA/1.0")

	notRevoked := redis.NewIntCmd(context.Background())
	notRevoked.SetVal(0)
	revoked := redis.NewIntCmd(context.Background())
	revoked.SetVal(1)

	cmd.EXPECT().Exists(gomock.Any(), "users:ssid:"+validSsid).Return(notRevoked).AnyTimes()
	cmd.EXPECT().Exists(gomock.Any(), "users:ssid:"+revokedSsid).Return(revoked).AnyTimes()

	server := gin.New()
	server.Use(NewLoginJWTMiddlewareBuilder(h).
		IgnorePaths("/public").
		IgnoreGETPrefix("/articles/pub/").
		Build())

	var gotUID int64
	server.GET("/private", func(c *gin.Context) {
		val, _ := c.Get("users")
		gotUID = val.(ijwt.UserClaims).Id
		c.Status(http.StatusOK)
	})
	server.GET("/public", func(c *gin.Context) {
		if val, ok := c.Get("users"); ok {
			gotUID = val.(ijwt.UserClaims).Id
		} else {
			gotUID = -1
		}
		c.Status(http.StatusOK)
	})
	server.GET("/articles/pub/1", func(c *gin.Context) { c.Status(http.StatusOK) })
	server.POST("/articles/pub/like", func(c *gin.Context) { c.Status(http.StatusOK) })

	// 1. Protected route without token -> 401
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	resp := httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusUnauthorized, resp.Code)

	// 2. Protected route with valid token & matching UA -> 200
	req = httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set("Authorization", "Bearer "+validToken)
	req.Header.Set("User-Agent", "TestUA/1.0")
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, int64(42), gotUID)

	// 3. Protected route with mismatched UA -> 401
	req = httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set("Authorization", "Bearer "+validToken)
	req.Header.Set("User-Agent", "EvilUA/9.9")
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusUnauthorized, resp.Code)

	// 4. Protected route with revoked session -> 401
	req = httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set("Authorization", "Bearer "+revokedToken)
	req.Header.Set("User-Agent", "TestUA/1.0")
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusUnauthorized, resp.Code)

	// 5. Protected route with uid=0 token -> 401
	req = httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set("Authorization", "Bearer "+zeroUIDToken)
	req.Header.Set("User-Agent", "TestUA/1.0")
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusUnauthorized, resp.Code)

	// 6. Public route anonymous -> 200, no user claims
	req = httptest.NewRequest(http.MethodGet, "/public", nil)
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, int64(-1), gotUID)

	// 7. Public route with valid token -> 200, populates optional user claims
	req = httptest.NewRequest(http.MethodGet, "/public", nil)
	req.Header.Set("Authorization", "Bearer "+validToken)
	req.Header.Set("User-Agent", "TestUA/1.0")
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, int64(42), gotUID)

	// 8. IgnoreGETPrefix allows GET, blocks POST
	req = httptest.NewRequest(http.MethodGet, "/articles/pub/1", nil)
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)

	req = httptest.NewRequest(http.MethodPost, "/articles/pub/like", nil)
	resp = httptest.NewRecorder()
	server.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusUnauthorized, resp.Code)
}
