package dao

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeArticleContent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "strips html tags and inline base64 img",
			in:   `<p>Hello <b>Go</b>!</p><img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAUA" alt="pic"/><p>第二段</p>`,
			want: "Hello Go ! 第二段",
		},
		{
			name: "strips markdown inline base64 image",
			in:   `正文开头 ![img](data:image/jpeg;base64,/9j/4AAQSkZJRgABAQAAAQABAAD) 正文结尾`,
			want: "正文开头 ![img]( ) 正文结尾",
		},
		{
			name: "strips script and style blocks and unescapes entities",
			in:   `<style>.a{color:red}</style><script>alert(1)</script><div>A &amp; B &lt;3</div>`,
			want: "A & B <3",
		},
		{
			name: "plain text unchanged",
			in:   "Go 并发编程 实战",
			want: "Go 并发编程 实战",
		},
		{
			name: "empty string",
			in:   "",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeArticleContent(tc.in)
			assert.Equal(t, tc.want, got)
			assert.NotContains(t, got, "data:image")
			assert.NotContains(t, got, "base64")
		})
	}
}
