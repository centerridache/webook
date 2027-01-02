package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestModerateArticle_HardBlockShortCircuitsLLM(t *testing.T) {
	var llmCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llmCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"allow\":true,\"reason\":\"ok\"}"}}]}`))
	}))
	defer srv.Close()

	prev := moderationCfgSnapshot.Load()
	t.Cleanup(func() { moderationCfgSnapshot.Store(prev) })

	cfg := defaultModerationConfig()
	cfg.Provider = "openai"
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	cfg.TimeoutMS = 5000
	moderationCfgSnapshot.Store(&cfg)

	// Hitting builtInStrictRiskCombos ("钓鱼"+"验证码") must reject immediately without calling LLM
	res, err := moderateArticle(context.Background(), "安全提醒", "这是一个钓鱼链接用来获取验证码的流程")
	require.NoError(t, err)
	assert.False(t, res.Allow)
	assert.Equal(t, "local", res.Provider)
	assert.Equal(t, int32(0), llmCalls.Load(), "LLM must not be called when strict risk combo hits")
}

func TestModerateArticle_CapsInputTextAndUsesMockOpenAI(t *testing.T) {
	var receivedUserPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if len(body.Messages) >= 2 {
			receivedUserPrompt = body.Messages[1].Content
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"allow\":true,\"reason\":\"审核通过\"}"}}]}`))
	}))
	defer srv.Close()

	prev := moderationCfgSnapshot.Load()
	t.Cleanup(func() { moderationCfgSnapshot.Store(prev) })

	cfg := defaultModerationConfig()
	cfg.Provider = "openai"
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	cfg.TimeoutMS = 5000
	moderationCfgSnapshot.Store(&cfg)

	hugeTitle := strings.Repeat("标", maxModerationTitleRunes+500)
	hugeContent := strings.Repeat("正", maxModerationContentRunes+2000)

	res, err := moderateArticle(context.Background(), hugeTitle, hugeContent)
	require.NoError(t, err)
	assert.True(t, res.Allow)
	assert.Equal(t, "openai", res.Provider)
	assert.LessOrEqual(t, utf8.RuneCountInString(receivedUserPrompt), maxModerationTitleRunes+maxModerationContentRunes+200)
}

func TestReloadModerationConfig_ConcurrentSnapshotReads(t *testing.T) {
	viper.Reset()
	prev := moderationCfgSnapshot.Load()
	t.Cleanup(func() {
		viper.Reset()
		moderationCfgSnapshot.Store(prev)
	})

	viper.Set("content_review.provider", "local")
	ReloadModerationConfig()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			ReloadModerationConfig()
		}()
		go func() {
			defer wg.Done()
			info := currentModerationRuntimeInfo()
			assert.Equal(t, "local", info.Provider)
		}()
	}
	wg.Wait()
}
