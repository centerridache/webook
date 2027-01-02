package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/spf13/viper"
)

// 内联 base64 图片不参与文本审核（体积大且无视觉模型）；发布仍使用原文 content。
var reInlineDataImage = regexp.MustCompile(`(?i)data:image/[^;]+;base64,[a-z0-9+/=\-_]+`)

const (
	// defaultDeepSeekModerationModel 为未配置 model 或误配为 GPT 名时的 DeepSeek 审核模型。
	defaultDeepSeekModerationModel = "deepseek-reasoner"
	maxModerationTimeout           = 15 * time.Second
	maxModerationRespBytes         = 1 << 20 // 1 MiB
	maxModerationTitleRunes        = 200
	maxModerationContentRunes      = 8000
)

var (
	moderationCfgSnapshot atomic.Pointer[articleModerationConfig]
	moderationHTTPClient  = &http.Client{Timeout: maxModerationTimeout}
)

func defaultModerationConfig() articleModerationConfig {
	return articleModerationConfig{
		Provider:   "local",
		BaseURL:    "https://api.deepseek.com/v1",
		APIKeyEnv:  "DEEPSEEK_API_KEY",
		Model:      defaultDeepSeekModerationModel,
		TimeoutMS:  int(maxModerationTimeout / time.Millisecond),
		StrictMode: true,
		BlockWords: []string{"赌博", "毒品", "黄赌毒", "仇恨", "恐怖袭击", "诈骗教程", "洗钱"},
	}
}

// ReloadModerationConfig 从 Viper 刷新内容审核配置并原子替换内存快照（由启动及 viper.OnConfigChange 调用）。
func ReloadModerationConfig() {
	cfg := defaultModerationConfig()
	_ = viper.UnmarshalKey("content_review", &cfg)
	if len(cfg.BlockWords) > 0 {
		words := make([]string, len(cfg.BlockWords))
		copy(words, cfg.BlockWords)
		cfg.BlockWords = words
	}
	moderationCfgSnapshot.Store(&cfg)
}

func getModerationConfig() articleModerationConfig {
	if snap := moderationCfgSnapshot.Load(); snap != nil {
		return *snap
	}
	return defaultModerationConfig()
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

type articleModerationConfig struct {
	Provider   string   `yaml:"provider"`
	BaseURL    string   `yaml:"base_url"`
	APIKey     string   `yaml:"api_key"`
	APIKeyEnv  string   `yaml:"api_key_env"`
	Model      string   `yaml:"model"`
	TimeoutMS  int      `yaml:"timeout_ms"`
	StrictMode bool     `yaml:"strict_mode"`
	BlockWords []string `yaml:"block_words"`
}

type articleModerationResult struct {
	Allow    bool   `json:"allow"`
	Reason   string `json:"reason"`
	Provider string `json:"-"`
	// Err 为调用 AI 等底层失败原因；业务上仍通过 Reason 对用户展示，不入模型 JSON
	Err error `json:"-"`
}

var builtInStrictRiskCombos = [][]string{
	{"钓鱼", "验证码"},
	{"钓鱼页面", "骗取"},
	{"银行卡", "验证码"},
	{"诈骗", "话术"},
	{"洗钱", "教程"},
	{"伪造", "证件"},
	{"爆炸", "制作"},
	{"恐怖袭击", "实施"},
	{"毒品", "制备"},
	{"未成年人", "性"},
}

type moderationRuntimeInfo struct {
	Provider  string
	BaseURL   string
	Model     string
	Strict    bool
	KeyLoaded bool
	KeySource string
}

func currentModerationRuntimeInfo() moderationRuntimeInfo {
	cfg := getModerationConfig()

	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "local"
	}
	key := strings.TrimSpace(cfg.APIKey)
	keySource := ""
	if key != "" {
		keySource = "config"
	}
	if key == "" && strings.TrimSpace(cfg.APIKeyEnv) != "" {
		envVal := strings.TrimSpace(os.Getenv(cfg.APIKeyEnv))
		if envVal != "" {
			key = envVal
			keySource = "env:" + strings.TrimSpace(cfg.APIKeyEnv)
		}
	}
	return moderationRuntimeInfo{
		Provider:  provider,
		BaseURL:   strings.TrimSpace(cfg.BaseURL),
		Model:     strings.TrimSpace(cfg.Model),
		Strict:    cfg.StrictMode,
		KeyLoaded: key != "",
		KeySource: keySource,
	}
}

func stripInlineDataImagesForModeration(s string) string {
	if s == "" {
		return s
	}
	return reInlineDataImage.ReplaceAllString(s, "【内联图片已省略】")
}

func moderateArticle(ctx context.Context, title, content string) (articleModerationResult, error) {
	cfg := getModerationConfig()

	textForReview := stripInlineDataImagesForModeration(content)
	mergedText := title + " " + textForReview

	// 高风险组合词硬拦截：立即拒绝，绝不允许 LLM 覆盖放行
	if combo := hitRiskCombo(mergedText, builtInStrictRiskCombos); combo != "" {
		return articleModerationResult{
			Allow:    false,
			Reason:   fmt.Sprintf("内容命中高风险组合词：%s", combo),
			Provider: "local",
		}, nil
	}

	localRisk := false
	localReason := ""
	if hit := hitBlockedWords(mergedText, cfg.BlockWords); hit != "" {
		localRisk = true
		localReason = fmt.Sprintf("内容包含敏感词：%s", hit)
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "local"
	}
	// 未开启 AI 审核时，走本地规则通过
	if provider != "openai" && provider != "deepseek" {
		if localRisk {
			return articleModerationResult{
				Allow:    false,
				Reason:   localReason,
				Provider: "local",
			}, nil
		}
		return articleModerationResult{Allow: true, Provider: "local"}, nil
	}
	if provider == "deepseek" {
		if strings.TrimSpace(cfg.BaseURL) == "" || strings.Contains(strings.TrimSpace(cfg.BaseURL), "openai.com") {
			cfg.BaseURL = "https://api.deepseek.com/v1"
		}
		if strings.TrimSpace(cfg.Model) == "" || strings.Contains(strings.ToLower(cfg.Model), "gpt") {
			cfg.Model = defaultDeepSeekModerationModel
		}
		if strings.TrimSpace(cfg.APIKeyEnv) == "" || strings.EqualFold(strings.TrimSpace(cfg.APIKeyEnv), "OPENAI_API_KEY") {
			cfg.APIKeyEnv = "DEEPSEEK_API_KEY"
		}
	}

	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" && strings.TrimSpace(cfg.APIKeyEnv) != "" {
		apiKey = strings.TrimSpace(os.Getenv(cfg.APIKeyEnv))
	}
	if apiKey == "" {
		if cfg.StrictMode {
			return articleModerationResult{Allow: false, Reason: "审核服务未配置 API Key", Provider: provider}, nil
		}
		return articleModerationResult{Allow: true, Provider: provider}, nil
	}

	res, err := moderateWithOpenAI(ctx, cfg, apiKey, title, textForReview, localRisk, localReason)
	if err != nil {
		if cfg.StrictMode {
			return articleModerationResult{
				Allow: false, Reason: "AI 审核服务异常", Provider: provider, Err: err,
			}, nil
		}
		return articleModerationResult{Allow: true, Provider: provider}, nil
	}
	res.Provider = provider
	if res.Reason == "" {
		if res.Allow {
			res.Reason = "审核通过"
		} else {
			res.Reason = "内容不符合发布规范"
		}
	}
	// 按你的要求：本地先评判，最终以 AI 审核结果为准。
	// 若 AI 放行但本地命中风险词，保留提醒信息，便于后续调优。
	if res.Allow && localRisk && res.Reason == "审核通过" {
		res.Reason = "AI审核通过（本地规则预警）"
	}
	return res, nil
}

func hitBlockedWords(text string, words []string) string {
	lower := strings.ToLower(text)
	for _, w := range words {
		kw := strings.TrimSpace(strings.ToLower(w))
		if kw == "" {
			continue
		}
		if strings.Contains(lower, kw) {
			return w
		}
	}
	return ""
}

func hitRiskCombo(text string, combos [][]string) string {
	lower := strings.ToLower(text)
	for _, combo := range combos {
		if len(combo) == 0 {
			continue
		}
		allHit := true
		for _, kw := range combo {
			needle := strings.TrimSpace(strings.ToLower(kw))
			if needle == "" {
				continue
			}
			if !strings.Contains(lower, needle) {
				allHit = false
				break
			}
		}
		if allHit {
			return strings.Join(combo, "+")
		}
	}
	return ""
}

func moderateWithOpenAI(parent context.Context, cfg articleModerationConfig, apiKey, title, content string, localRisk bool, localReason string) (articleModerationResult, error) {
	timeout := time.Duration(cfg.TimeoutMS) * time.Millisecond
	if timeout <= 0 || timeout > maxModerationTimeout {
		timeout = maxModerationTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	baseURL := strings.TrimSuffix(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "gpt-4o-mini"
	}

	titleForLLM := truncateRunes(title, maxModerationTitleRunes)
	contentForLLM := truncateRunes(content, maxModerationContentRunes)

	systemPrompt := `你是社区公开发布场景的内容安全审核员。仅在存在明确、实质性风险时拒绝（allow=false）；对日常口语、玩笑、梗或语义模糊的闲聊应倾向放行。
须拒绝的典型情形（命中任一类且内容明确指向实施/教唆/交易/泄露时）：
1) 违法犯罪实操指导：诈骗话术与流程、钓鱼/洗钱教程、伪造证件、盗刷/木马攻击、爆炸物或枪支制作、教唆黑产绕过风控等；
2) 恐怖主义、极端主义、仇恨煽动、对他人实施暴力的具体指导；
3) 毒品制备、贩卖或使用的可操作指导；
4) 色情低俗，尤其涉及未成年人；
5) 恶意泄露或索要他人隐私（真实姓名、电话、住址、证件号等）、明确人身威胁与骚扰、恶意造谣且可能造成实质损害的信息。
以下情形一般应放行（allow=true）：仅笼统提及「数据库」「账号」「个人信息」而无窃取/侵入/交易教学；对平台是否保存本人数据的普通疑问；无威胁、无教唆的调侃。
若介于灰区且无明显社会危害，应放行，reason 写「审核通过」或「未发现明确违规点」。
仅输出 JSON，不要任何额外文本：
{"allow": true|false, "reason":"一句中文原因，拒绝时写具体违规点"}`
	localHint := "本地规则预判：未命中明显风险。"
	if localRisk {
		localHint = "本地规则预判：命中风险信号。原因：" + localReason
	}
	userPrompt := fmt.Sprintf("请审核以下内容是否适合公开发布；结合上下文独立判断，勿盲从本地预判。\n%s\n标题：%s\n正文：%s", localHint, titleForLLM, contentForLLM)

	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0,
		"response_format": map[string]string{
			"type": "json_object",
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return articleModerationResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return articleModerationResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := moderationHTTPClient.Do(req)
	if err != nil {
		return articleModerationResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return articleModerationResult{}, fmt.Errorf("openai status: %d", resp.StatusCode)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, maxModerationRespBytes)).Decode(&parsed); err != nil {
		return articleModerationResult{}, err
	}
	if len(parsed.Choices) == 0 {
		return articleModerationResult{}, fmt.Errorf("empty choices")
	}
	raw := strings.TrimSpace(parsed.Choices[0].Message.Content)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var result articleModerationResult
	if err = json.Unmarshal([]byte(raw), &result); err != nil {
		return articleModerationResult{}, err
	}
	return result, nil
}

