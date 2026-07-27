package aliyundm

import (
	"strings"
	"testing"
)

func TestVerifyCodeMailHTML_containsCodeAndEscapes(t *testing.T) {
	html := VerifyCodeMailHTML("WeBook", "a<b@test.com", "654321", 8)
	if !strings.Contains(html, "654321") {
		t.Fatal("expected code in html")
	}
	if strings.Contains(html, "<b@test") {
		t.Fatal("email should be escaped")
	}
	if !strings.Contains(html, "&lt;b@test") {
		t.Fatal("expected escaped lt in email")
	}
}
