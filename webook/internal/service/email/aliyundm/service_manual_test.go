//go:build manual

package aliyundm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alibabacloud-go/tea/dara"
)

// 与官方示例一致：凭据链 + SingleSendMailWithOptions。
//
// 运行前设置环境变量（与阿里云文档一致）：
//   ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET
// 或配置 ~/.aliyun/config.json 等凭据链方式。
//
// go test -tags=manual -v -run TestSingleSendMail ./webook/internal/service/email/aliyundm/
//
// 将下面常量改成你在控制台配置的发信地址与测试收件箱。

const (
	testAccountName = "noreply@example.com" // 控制台「发信地址」
	testToAddress   = "test@example.com"
	demoVerifyCode  = "123456"
)

func TestSingleSendMail(t *testing.T) {
	client, err := NewClientFromCredential()
	if err != nil {
		t.Fatalf("创建 DM Client 失败: %v", err)
	}

	subject := VerifyCodeMailSubject("WeBook")
	htmlBody := VerifyCodeMailHTML("WeBook", testToAddress, demoVerifyCode, 10)
	textBody := VerifyCodeMailText("WeBook", testToAddress, demoVerifyCode, 10)

	t.Logf("AccountName: %s", testAccountName)
	t.Logf("ToAddress:   %s", testToAddress)
	t.Logf("Subject:     %s", subject)

	resp, err := SingleSendMail(t.Context(), client, testAccountName, testToAddress, subject, htmlBody, textBody)
	if err != nil {
		logDMError(t, err)
		t.Fatal(err)
	}

	t.Logf("完整响应: %+v", resp)
	if resp.Body != nil {
		t.Logf("RequestId: %s", dara.StringValue(resp.Body.RequestId))
		t.Logf("EnvId:     %s", dara.StringValue(resp.Body.EnvId))
	}
}

func logDMError(t *testing.T, err error) {
	t.Helper()
	t.Logf("err: %v", err)
	type sdkErr interface {
		Error() string
		Code() *string
		Message() *string
		Data() *string
	}
	if e, ok := err.(sdkErr); ok {
		t.Logf("SDK Code: %s", dara.StringValue(e.Code()))
		t.Logf("SDK Message: %s", dara.StringValue(e.Message()))
		if data := dara.StringValue(e.Data()); data != "" {
			var raw map[string]any
			_ = json.NewDecoder(strings.NewReader(data)).Decode(&raw)
			if raw != nil {
				t.Logf("Recommend: %v", raw["Recommend"])
			}
		}
	}
}
