//go:build manual

package dypnsauth

import (
	"encoding/json"
	"strings"
	"testing"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dypnsapi "github.com/alibabacloud-go/dypnsapi-20170525/v3/client"
	util "github.com/alibabacloud-go/tea-utils/v2/service"
	"github.com/alibabacloud-go/tea/tea"
)

// go test -tags=manual -v -run TestSender  ./webook/internal/service/sms/dypnsauth/
// go test -tags=manual -v -run TestVerify  ./webook/internal/service/sms/dypnsauth/
// TestVerify 需要先跑 TestSender 收到短信，然后把收到的验证码填到 verifyCode 常量里再运行。

const (
	akID     = "" // 从环境变量 ALIBABA_CLOUD_ACCESS_KEY_ID 读取，或在此填写测试用 AK
	akSecret = "" // 从环境变量 ALIBABA_CLOUD_ACCESS_KEY_SECRET 读取

	testEndpoint = "dypnsapi.aliyuncs.com"
	testPhone    = "13800138000" // 改成你的测试手机号
	testSign     = "你的短信签名"
	testTplCode  = "SMS_000000"
	testTplParam = `{"code":"##code##","min":"5"}`

	// 先运行 TestSender，收到短信后把验证码填到这里，再运行 TestVerify
	verifyCode = "填入收到的验证码"
)

func TestSender(t *testing.T) {
	t.Logf("=== 请求参数 ===")
	t.Logf("AccessKeyId     : %s", akID)
	t.Logf("AccessKeySecret : %s", akSecret)
	t.Logf("Endpoint        : %s", testEndpoint)
	t.Logf("PhoneNumber     : %s", testPhone)
	t.Logf("SignName        : %s", testSign)
	t.Logf("TemplateCode    : %s", testTplCode)
	t.Logf("TemplateParam   : %s", testTplParam)

	config := &openapi.Config{
		AccessKeyId:     tea.String(akID),
		AccessKeySecret: tea.String(akSecret),
		Endpoint:        tea.String(testEndpoint),
	}
	client, err := dypnsapi.NewClient(config)
	if err != nil {
		t.Fatalf("创建 Client 失败: %v", err)
	}

	req := &dypnsapi.SendSmsVerifyCodeRequest{
		SignName:      tea.String(testSign),
		TemplateCode:  tea.String(testTplCode),
		PhoneNumber:   tea.String(testPhone),
		TemplateParam: tea.String(testTplParam),
	}
	runtime := &util.RuntimeOptions{}

	resp, err := client.SendSmsVerifyCodeWithOptions(req, runtime)
	if err != nil {
		logTeaError(t, err)
		t.Fatal(err)
	}

	t.Logf("=== 响应 ===")
	t.Logf("完整响应: %+v", resp)

	if resp == nil || resp.Body == nil {
		t.Fatal("响应 Body 为空")
	}
	b := resp.Body
	t.Logf("Code          : %s", tea.StringValue(b.Code))
	t.Logf("Success       : %v", tea.BoolValue(b.Success))
	t.Logf("Message       : %s", tea.StringValue(b.Message))
	t.Logf("RequestId     : %s", tea.StringValue(b.RequestId))
	if ad := tea.StringValue(b.AccessDeniedDetail); ad != "" {
		t.Logf("AccessDeniedDetail: %s", ad)
	}

	if tea.StringValue(b.Code) != "OK" || !tea.BoolValue(b.Success) {
		t.Fatalf("发送失败: Code=%s Message=%s", tea.StringValue(b.Code), tea.StringValue(b.Message))
	}
}

func TestVerify(t *testing.T) {
	if verifyCode == "填入收到的验证码" {
		t.Fatal("请先运行 TestSender 收到短信，把验证码填入 verifyCode 常量，再运行本测试")
	}

	t.Logf("=== 请求参数 ===")
	t.Logf("AccessKeyId  : %s", akID)
	t.Logf("PhoneNumber  : %s", testPhone)
	t.Logf("VerifyCode   : %s", verifyCode)

	config := &openapi.Config{
		AccessKeyId:     tea.String(akID),
		AccessKeySecret: tea.String(akSecret),
		Endpoint:        tea.String(testEndpoint),
	}
	client, err := dypnsapi.NewClient(config)
	if err != nil {
		t.Fatalf("创建 Client 失败: %v", err)
	}

	req := &dypnsapi.CheckSmsVerifyCodeRequest{
		PhoneNumber: tea.String(testPhone),
		VerifyCode:  tea.String(verifyCode),
	}
	runtime := &util.RuntimeOptions{}

	resp, err := client.CheckSmsVerifyCodeWithOptions(req, runtime)
	if err != nil {
		// isv.ValidateFail = 验证码错误或已过期（业务失败，非系统错误）
		if sdkErr, ok := err.(*tea.SDKError); ok && tea.StringValue(sdkErr.Code) == "isv.ValidateFail" {
			t.Fatalf("验证码错误或已过期 (isv.ValidateFail)：请先确认 TestSender 成功发出短信，再把收到的验证码填入 verifyCode，并在 5 分钟内运行本测试")
		}
		logTeaError(t, err)
		t.Fatal(err)
	}

	t.Logf("=== 响应 ===")
	t.Logf("完整响应: %+v", resp)

	if resp == nil || resp.Body == nil {
		t.Fatal("响应 Body 为空")
	}
	b := resp.Body
	t.Logf("Code         : %s", tea.StringValue(b.Code))
	t.Logf("Success      : %v", tea.BoolValue(b.Success))
	t.Logf("Message      : %s", tea.StringValue(b.Message))
	//t.Logf("RequestId    : %s", tea.StringValue(b.RequestId))
	if b.Model != nil {
		t.Logf("VerifyResult : %s", tea.StringValue(b.Model.VerifyResult))
	}
	if ad := tea.StringValue(b.AccessDeniedDetail); ad != "" {
		t.Logf("AccessDeniedDetail: %s", ad)
	}

	if tea.StringValue(b.Code) != "OK" || !tea.BoolValue(b.Success) {
		t.Fatalf("核验接口出错: Code=%s Message=%s", tea.StringValue(b.Code), tea.StringValue(b.Message))
	}
	if b.Model == nil || tea.StringValue(b.Model.VerifyResult) != "PASS" {
		result := ""
		if b.Model != nil {
			result = tea.StringValue(b.Model.VerifyResult)
		}
		t.Fatalf("验证码不正确，VerifyResult=%s", result)
	}
	t.Log("验证码核验通过")
}

func logTeaError(t *testing.T, err error) {
	t.Helper()
	sdkErr, ok := err.(*tea.SDKError)
	if !ok {
		t.Logf("err: %v", err)
		return
	}
	t.Logf("SDK Code: %s", tea.StringValue(sdkErr.Code))
	t.Logf("SDK Message: %s", tea.StringValue(sdkErr.Message))
	if data := tea.StringValue(sdkErr.Data); data != "" {
		var raw interface{}
		_ = json.NewDecoder(strings.NewReader(data)).Decode(&raw)
		if m, ok := raw.(map[string]interface{}); ok {
			t.Logf("Recommend: %v", m["Recommend"])
		}
	}
}
