package dypnsauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizePhoneNumber(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"11位国内号", "13800138000", "13800138000"},
		{"带+86", "+8613800138000", "13800138000"},
		{"无加号86前缀", "8613800138000", "13800138000"},
		{"含空格", " 13800138000 ", "13800138000"},
		{"已是13位86开头", "8613800138000", "13800138000"},
		{"非标准长度原样返回", "12345", "12345"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizePhoneNumber(tc.in)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTryNewFromEnv_NoAccessKey(t *testing.T) {
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_ID", "")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET", "")
	t.Setenv("ALIYUN_ACCESS_KEY_ID", "")
	t.Setenv("ALIYUN_ACCESS_KEY_SECRET", "")

	svc, ok, err := TryNewFromEnv()
	assert.Nil(t, svc)
	assert.False(t, ok)
	assert.NoError(t, err)
}

func TestTryNewFromEnv_MissingSignOrTemplate(t *testing.T) {
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_ID", "test-ak")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET", "test-sk")
	t.Setenv("ALIYUN_DYPNS_SIGN_NAME", "")
	t.Setenv("ALIYUN_DYPNS_TEMPLATE_CODE", "")

	svc, ok, err := TryNewFromEnv()
	assert.Nil(t, svc)
	assert.True(t, ok)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ALIYUN_DYPNS")
}

func TestTryNewFromEnv_AliyunKeyAliases(t *testing.T) {
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_ID", "")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET", "")
	t.Setenv("ALIYUN_ACCESS_KEY_ID", "ak-from-alias")
	t.Setenv("ALIYUN_ACCESS_KEY_SECRET", "sk-from-alias")
	t.Setenv("ALIYUN_DYPNS_SIGN_NAME", "测签")
	t.Setenv("ALIYUN_DYPNS_TEMPLATE_CODE", "SMS_TEST_001")

	svc, ok, err := TryNewFromEnv()
	require.NoError(t, err)
	assert.True(t, ok)
	require.NotNil(t, svc)
}

func TestTemplateParamFromEnv(t *testing.T) {
	t.Setenv("ALIYUN_DYPNS_TEMPLATE_PARAM", "")
	t.Setenv("ALIYUN_DYPNS_TEMPLATE_MINUTES", "5")
	assert.Equal(t, `{"code":"##code##","min":"5"}`, templateParamFromEnv())

	t.Setenv("ALIYUN_DYPNS_TEMPLATE_MINUTES", "")
	t.Setenv("ALIYUN_DYPNS_TEMPLATE_PARAM", `{"code":"##code##","min":"10"}`)
	assert.Equal(t, `{"code":"##code##","min":"10"}`, templateParamFromEnv())
}

func TestNewService_DefaultTemplateParamAndLengths(t *testing.T) {
	// client 为 nil 时仅校验默认值构造，不调用 API
	s := NewService(nil, "签", "SMS_X", "", 0, 0, 0)
	require.NotNil(t, s)
	assert.Equal(t, `{"code":"##code##"}`, s.templateParam)
	assert.EqualValues(t, 6, s.codeLength)
	assert.EqualValues(t, 300, s.validSeconds)
	assert.EqualValues(t, 60, s.sendInterval)
}
