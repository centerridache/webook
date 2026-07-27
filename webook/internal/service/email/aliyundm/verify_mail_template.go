package aliyundm

import (
	"fmt"
	"html"
)

const defaultAppName = "WeBook"

// VerifyCodeMailSubject 注册/登录验证码邮件标题。
func VerifyCodeMailSubject(appName string) string {
	if appName == "" {
		appName = defaultAppName
	}
	return fmt.Sprintf("%s 验证码", appName)
}

// VerifyCodeMailText 纯文本正文（不支持 HTML 的客户端）。
func VerifyCodeMailText(appName, toEmail, code string, validMinutes int) string {
	if appName == "" {
		appName = defaultAppName
	}
	if validMinutes <= 0 {
		validMinutes = 10
	}
	return fmt.Sprintf(
		"%s\n\n您好，\n\n您正在使用邮箱 %s 进行验证。\n验证码：%s\n\n%d 分钟内有效，请勿泄露给他人。\n如非本人操作，请忽略本邮件。\n",
		appName, toEmail, code, validMinutes,
	)
}

// VerifyCodeMailHTML 带版式的 HTML 邮件（表格布局 + 内联样式，兼顾 Gmail / Outlook / QQ 邮箱）。
// 动效说明：邮件客户端普遍不支持 CSS animation；此处用渐变条、阴影与圆角营造层次感。
func VerifyCodeMailHTML(appName, toEmail, code string, validMinutes int) string {
	if appName == "" {
		appName = defaultAppName
	}
	if validMinutes <= 0 {
		validMinutes = 10
	}
	safeApp := html.EscapeString(appName)
	safeTo := html.EscapeString(toEmail)
	safeCode := html.EscapeString(code)

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>验证码</title>
</head>
<body style="margin:0;padding:0;background:#eef2f7;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,sans-serif;">
<table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="background:linear-gradient(160deg,#1e293b 0%%,#334155 45%%,#eef2f7 45%%);padding:40px 16px;">
  <tr>
    <td align="center">
      <table role="presentation" width="100%%" style="max-width:520px;border-collapse:collapse;">
        <tr>
          <td style="padding:0 0 24px 0;text-align:center;">
            <span style="display:inline-block;padding:10px 18px;border-radius:999px;background:rgba(255,255,255,0.12);color:#e2e8f0;font-size:13px;letter-spacing:0.08em;">安全验证</span>
          </td>
        </tr>
        <tr>
          <td style="background:#ffffff;border-radius:16px;box-shadow:0 12px 40px rgba(15,23,42,0.12);overflow:hidden;">
            <table role="presentation" width="100%%" cellspacing="0" cellpadding="0">
              <tr>
                <td style="padding:28px 32px 8px 32px;">
                  <p style="margin:0;font-size:22px;font-weight:700;color:#0f172a;letter-spacing:-0.02em;">%s</p>
                  <p style="margin:10px 0 0 0;font-size:14px;color:#64748b;line-height:1.6;">您正在使用邮箱 <strong style="color:#334155;">%s</strong> 完成验证</p>
                </td>
              </tr>
              <tr>
                <td align="center" style="padding:24px 32px 8px 32px;">
                  <div style="display:inline-block;padding:4px;border-radius:14px;background:linear-gradient(135deg,#6366f1,#8b5cf6);box-shadow:0 4px 14px rgba(99,102,241,0.35);">
                    <table role="presentation" cellspacing="0" cellpadding="0" style="border-radius:12px;background:#ffffff;">
                      <tr>
                        <td style="padding:20px 36px;font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,'Liberation Mono','Courier New',monospace;font-size:32px;font-weight:700;letter-spacing:0.35em;color:#1e1b4b;text-align:center;">%s</td>
                      </tr>
                    </table>
                  </div>
                </td>
              </tr>
              <tr>
                <td align="center" style="padding:8px 32px 0 32px;">
                  <p style="margin:0;font-size:12px;color:#94a3b8;">请在 <strong style="color:#64748b;">%d 分钟</strong> 内输入，过期后请重新获取</p>
                </td>
              </tr>
              <tr>
                <td style="padding:28px 32px 32px 32px;">
                  <table role="presentation" width="100%%" style="background:#f8fafc;border-radius:12px;border:1px solid #e2e8f0;">
                    <tr>
                      <td style="padding:14px 18px;font-size:12px;color:#64748b;line-height:1.65;">
                        <span style="color:#94a3b8;">提示：</span>请勿将验证码告知他人。如非本人操作，请忽略本邮件。
                      </td>
                    </tr>
                  </table>
                </td>
              </tr>
            </table>
          </td>
        </tr>
        <tr>
          <td style="padding:20px 8px 0 8px;text-align:center;font-size:11px;color:#94a3b8;line-height:1.5;">
            本邮件由系统自动发送，请勿直接回复
          </td>
        </tr>
      </table>
    </td>
  </tr>
</table>
</body>
</html>`, safeApp, safeTo, safeCode, validMinutes)
}
