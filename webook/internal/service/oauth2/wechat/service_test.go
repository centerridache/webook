//go:build e2e

package wechat

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_service_e2e_VerifyCode(t *testing.T) {
	appId, ok := os.LookupEnv("WECHAT_APP_ID")
	if !ok {
		panic("未配置 WECHAT_APP_ID")
	}
	appKey, ok := os.LookupEnv("WECHAT_APP_SECRET")
	if !ok {
		panic("未配置 WECHAT_APP_SECRET")
	}
	svc := NewService(appId, appKey)
	// TODO 这里需要在前端扫码获取到相应的字段值
	svc.VerifyCode(context.Background(), "code", "state")
	require.NoError(t, err)
	t.Log(res)
}
