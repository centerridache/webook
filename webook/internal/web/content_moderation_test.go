package web

import (
	"strings"
	"testing"
)

func TestStripInlineDataImagesForModeration(t *testing.T) {
	t.Parallel()
	const b64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	raw := `前言 data:image/png;base64,` + b64 + ` 后记`
	got := stripInlineDataImagesForModeration(raw)
	want := "前言 【内联图片已省略】 后记"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if stripInlineDataImagesForModeration("") != "" {
		t.Fatal("empty")
	}
	raw2 := `DATA:IMAGE/SVG+XML;base64,` + b64
	if !strings.Contains(stripInlineDataImagesForModeration(raw2), "【内联图片已省略】") {
		t.Fatalf("case insensitive: %q", stripInlineDataImagesForModeration(raw2))
	}
}
