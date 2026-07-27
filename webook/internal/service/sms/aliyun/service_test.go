//go:build manual

package aliyun

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// 配置环境变量后手动执行：ALIBABA_CLOUD_ACCESS_KEY_ID/SECRET、ALIYUN_SMS_SIGN_NAME、
// 可选 ALIYUN_SMS_REGION_ID、ALIYUN_SMS_TEMPLATE_PARAM_KEYS（默认 code）。
// 将模板 CODE、手机号改为你的测试资源。
func TestAliyunSendManual(t *testing.T) {
	_, ok := os.LookupEnv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	if !ok {
		t.Skip("未配置 ALIBABA_CLOUD_ACCESS_KEY_ID")
	}
	logger, _ := zap.NewDevelopment()
	zap.ReplaceGlobals(logger)

	svc, ok, err := TryNewFromEnv()
	require.True(t, ok)
	require.NoError(t, err)

	templateCode := os.Getenv("ALIYUN_SMS_TEST_TEMPLATE_CODE")
	if templateCode == "" {
		t.Fatal("请设置 ALIYUN_SMS_TEST_TEMPLATE_CODE（如 SMS_xxx）")
	}
	phone := os.Getenv("ALIYUN_SMS_TEST_PHONE")
	if phone == "" {
		t.Fatal("请设置 ALIYUN_SMS_TEST_PHONE")
	}

	err = svc.Send(context.Background(), templateCode, []string{"123456"}, phone)
	assert.NoError(t, err)
}
