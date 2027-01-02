package wechat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/logger"
)

func TestService_AuthURL_EncodesQueryParams(t *testing.T) {
	t.Setenv("WECHAT_REDIRECT_URI", "https://example.com/oauth2/wechat/callback")
	svc := NewService("wx-app-1", "wx-secret-1", &logger.NopLogger{})

	rawURL, err := svc.AuthURL(context.Background(), "state-123&evil=1")
	require.NoError(t, err)

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)
	assert.Equal(t, "wx-app-1", parsed.Query().Get("appid"))
	assert.Equal(t, "https://example.com/oauth2/wechat/callback", parsed.Query().Get("redirect_uri"))
	assert.Equal(t, "state-123&evil=1", parsed.Query().Get("state"))
	assert.Equal(t, "wechat_redirect", parsed.Fragment)
}

func TestService_VerifyCode_ValidatesOpenIDAndUsesQueryEncoding(t *testing.T) {
	t.Run("正常返回 openid 和 unionid", func(t *testing.T) {
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"openid":"open-123","unionid":"union-456"}`))
		}))
		defer srv.Close()

		svc := NewService("app1", "sec1", &logger.NopLogger{}).(*service)
		assert.Equal(t, 5*time.Second, svc.client.Timeout)
		svc.tokenBaseURL = srv.URL

		info, err := svc.VerifyCode(context.Background(), "code&injected=1")
		require.NoError(t, err)
		assert.Equal(t, "open-123", info.OpenID)
		assert.Equal(t, "union-456", info.UnionID)
		assert.Equal(t, "code&injected=1", gotQuery.Get("code"))
		assert.Empty(t, gotQuery.Get("injected"))
	})

	t.Run("空 openid 必须拒绝", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"errcode":0,"openid":""}`))
		}))
		defer srv.Close()

		svc := NewService("app1", "sec1", &logger.NopLogger{}).(*service)
		svc.tokenBaseURL = srv.URL

		_, err := svc.VerifyCode(context.Background(), "any-code")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "openid")
	})
}
