package web

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeArticleHTML(t *testing.T) {
	t.Parallel()

	t.Run("剥离 script/onerror/javascript 伪协议并保留富文本与安全图片", func(t *testing.T) {
		raw := `<p style="color: #333; background-image: url(javascript:alert(1))">正常段落<strong>加粗</strong></p>` +
			`<script>alert('xss')</script>` +
			`<img src="x" onerror="alert(document.cookie)" alt="pic">` +
			`<a href="javascript:alert(1)">恶意链接</a>` +
			`<a href="https://example.com" target="_blank">安全外链</a>` +
			`<img src="data:image/svg+xml;base64,PHN2Zz4=">` +
			`<img src="data:image/png;base64,iVBORw0KGgo=" alt="ok">`
		got := sanitizeArticleHTML(raw)

		assert.NotContains(t, got, "<script")
		assert.NotContains(t, got, "onerror")
		assert.NotContains(t, got, "javascript:")
		assert.NotContains(t, got, "image/svg+xml")
		assert.Contains(t, got, "<strong>加粗</strong>")
		assert.Contains(t, got, `rel="noopener noreferrer"`)
		assert.Contains(t, got, `data:image/png;base64,iVBORw0KGgo=`)
		assert.True(t, strings.Contains(got, `style="color: #333"`))
	})
}
