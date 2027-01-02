package job

import (
	"context"
	"errors"
	"fmt"
	htmlpkg "html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	rlock "github.com/gotomicro/redis-lock"
	"github.com/webook-project/webook/webook/internal/repository/dao"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

const (
	aiNewsDigestLockKey = "rlock:cron_job:ai_news_digest"
	aiNewsDigestLockTTL = 4 * time.Minute
)

// AINewsDigestJob 定时抓取 Zeli 中文首页上的条目（标题、原文 url、卡片内中文摘要），供 GET /digest/ai-news 展示。
type AINewsDigestJob struct {
	db         *gorm.DB
	l          logger.LoggerV1
	lockClient *rlock.Client
	lockKey    string
	lockTTL    time.Duration
}

func NewAINewsDigestJob(db *gorm.DB, l logger.LoggerV1) *AINewsDigestJob {
	return &AINewsDigestJob{
		db:      db,
		l:       l,
		lockKey: aiNewsDigestLockKey,
		lockTTL: aiNewsDigestLockTTL,
	}
}

// SetLockClient 注入可选分布式锁客户端（保持构造函数向后兼容）。
func (a *AINewsDigestJob) SetLockClient(client *rlock.Client) {
	a.lockClient = client
}

func (a *AINewsDigestJob) Name() string {
	return "AINewsDigest"
}

func (a *AINewsDigestJob) Run() error {
	if !viper.GetBool("jobs.ai_news_digest.enable") {
		return nil
	}
	if a.lockClient != nil {
		lockKey := a.lockKey
		if lockKey == "" {
			lockKey = aiNewsDigestLockKey
		}
		lockTTL := a.lockTTL
		if lockTTL <= 0 {
			lockTTL = aiNewsDigestLockTTL
		}
		lockCtx, lockCancel := context.WithTimeout(context.Background(), 2*time.Second)
		lock, err := a.lockClient.TryLock(lockCtx, lockKey, lockTTL)
		lockCancel()
		if err != nil {
			if errors.Is(err, rlock.ErrFailedToPreemptLock) {
				if a.l != nil {
					a.l.Info("AI 新闻速递任务未抢到分布式锁，跳过本次执行", logger.String("key", lockKey))
				}
				return nil
			}
			if a.l != nil {
				a.l.Warn("AI 新闻速递任务获取分布式锁失败", logger.String("key", lockKey), logger.Error(err))
			}
			return err
		}
		defer func() {
			unlockCtx, unlockCancel := context.WithTimeout(context.Background(), time.Second)
			defer unlockCancel()
			if uErr := lock.Unlock(unlockCtx); uErr != nil && !errors.Is(uErr, rlock.ErrLockNotHold) && a.l != nil {
				a.l.Warn("释放 AI 新闻速递分布式锁失败", logger.String("key", lockKey), logger.Error(uErr))
			}
		}()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	if err := a.db.WithContext(ctx).AutoMigrate(&dao.AINewsDigestItem{}); err != nil {
		return err
	}

	maxItems := viper.GetInt("jobs.ai_news_digest.max_items")
	if maxItems <= 0 {
		maxItems = 15
	}
	maxScan := viper.GetInt("jobs.ai_news_digest.hn_scan_limit")
	if maxScan <= 0 {
		maxScan = 80
	}
	pageURL := strings.TrimSpace(viper.GetString("jobs.ai_news_digest.zeli_url"))
	if pageURL == "" {
		pageURL = "https://zeli.app/zh"
	}

	summaryMax := viper.GetInt("jobs.ai_news_digest.summary_max_runes")
	if summaryMax <= 0 {
		summaryMax = 2000
	}

	client := &http.Client{Timeout: 35 * time.Second}
	items, scanned, err := fetchZeliDigestItems(ctx, client, pageURL, maxItems, maxScan, summaryMax)
	if err != nil {
		return err
	}

	batchID := time.Now().UnixMilli()
	now := batchID
	rows := make([]dao.AINewsDigestItem, 0, len(items))
	for i, it := range items {
		rows = append(rows, dao.AINewsDigestItem{
			BatchID:   batchID,
			SortOrder: i + 1,
			HNID:      it.hnID,
			Title:     truncateRunes(it.title, 500),
			URL:       truncateRunes(it.link, 1000),
			Summary:   truncateRunes(it.summary, 8000),
			Score:     it.score,
			FetchedAt: now,
		})
	}

	return a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
		if a.l != nil {
			a.l.Info("AI 新闻速递抓取完成",
				logger.String("source", "zeli"),
				logger.String("zeli_url", pageURL),
				logger.Int64("batch_id", batchID),
				logger.Int64("items", int64(len(rows))),
				logger.Int64("scanned_hn_links", int64(scanned)))
		}
		return nil
	})
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

var (
	reZeliHN   = regexp.MustCompile(`https://news\.ycombinator\.com/item\?id=([0-9]+)`)
	reZeliA    = regexp.MustCompile(`<a[^>]*href="(https?://[^"]+)"[^>]*>([^<]*)</a>`)
	reZeliScript = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	reZeliStyle  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	reZeliTags   = regexp.MustCompile(`<[^>]+>`)
	reZeliQuote = regexp.MustCompile(`「([^」]{10,800})」`)
	reZeliCurly = regexp.MustCompile("\u201c([^\u201d]{10,800})\u201d")
)

type zeliItem struct {
	title   string
	link    string
	summary string
	hnID    int64
	score   int
}

func zeliOriginalLinkOK(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	if u == "" {
		return false
	}
	badPrefixes := []string{
		"https://news.ycombinator.com",
		"http://news.ycombinator.com",
		"https://www.ycombinator.com",
		"https://wsrv.nl",
		"https://zeli.app",
		"http://zeli.app",
		"https://www.google.com",
		"https://google.com",
		"https://www.googletagmanager.com",
		"https://fonts.googleapis.com",
		"https://fonts.gstatic.com",
		"mailto:",
	}
	for _, p := range badPrefixes {
		if strings.HasPrefix(u, p) {
			return false
		}
	}
	return true
}

func fetchZeliDigestItems(ctx context.Context, c *http.Client, pageURL string, maxItems, maxScan, summaryMaxRunes int) ([]zeliItem, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("zeli: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
	if err != nil {
		return nil, 0, err
	}
	html := string(body)

	hnMatches := reZeliHN.FindAllStringSubmatchIndex(html, -1)
	var out []zeliItem
	seenHN := make(map[int64]struct{})
	scanned := 0
	scoreBase := 1000000

	for i, sub := range hnMatches {
		if ctx.Err() != nil {
			return out, scanned, ctx.Err()
		}
		scanned++
		if scanned > maxScan {
			break
		}
		idStr := html[sub[2]:sub[3]]
		hnID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			continue
		}
		if _, ok := seenHN[hnID]; ok {
			continue
		}

		hnPos := sub[0]
		winStart := hnPos - 14000
		if winStart < 0 {
			winStart = 0
		}
		window := html[winStart:hnPos]

		var bestHref, bestTitle string
		for _, am := range reZeliA.FindAllStringSubmatchIndex(window, -1) {
			href := window[am[2]:am[3]]
			title := strings.TrimSpace(window[am[4]:am[5]])
			if !zeliOriginalLinkOK(href) || title == "" {
				continue
			}
			bestHref, bestTitle = href, title
		}
		if bestHref == "" {
			continue
		}

		title := strings.TrimSpace(htmlpkg.UnescapeString(bestTitle))
		if title == "" {
			continue
		}

		hnEnd := sub[1]
		nextHN := len(html)
		if i+1 < len(hnMatches) {
			nextHN = hnMatches[i+1][0]
		}
		fwdEnd := hnEnd + 28000
		if nextHN < fwdEnd {
			fwdEnd = nextHN
		}
		summary := zeliExtractSummary(html[hnEnd:fwdEnd], summaryMaxRunes)

		seenHN[hnID] = struct{}{}
		out = append(out, zeliItem{
			title:   title,
			link:    strings.TrimSpace(bestHref),
			summary: summary,
			hnID:    hnID,
			score:   scoreBase,
		})
		scoreBase--
		if len(out) >= maxItems {
			break
		}
	}

	if len(out) == 0 {
		return nil, scanned, fmt.Errorf("zeli: no items parsed (page layout or network changed?)")
	}
	return out, scanned, nil
}

// zeliExtractSummary 从 HN 讨论链接之后的 HTML 片段里取出中文摘要（正文 + 可选「」引句）。
func zeliExtractSummary(fragment string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 2000
	}
	var quote string
	if m := reZeliQuote.FindStringSubmatch(fragment); len(m) > 1 {
		quote = strings.TrimSpace(m[1])
	}
	if quote == "" {
		if m := reZeliCurly.FindStringSubmatch(fragment); len(m) > 1 {
			quote = strings.TrimSpace(m[1])
		}
	}

	s := reZeliScript.ReplaceAllString(fragment, " ")
	s = reZeliStyle.ReplaceAllString(s, " ")
	s = strings.NewReplacer(
		"</p>", "\n", "</P>", "\n",
		"<br>", "\n", "<br/>", "\n", "<br />", "\n",
		"</div>", "\n", "</DIV>", "\n",
	).Replace(s)
	s = reZeliTags.ReplaceAllString(s, " ")
	s = strings.TrimSpace(htmlpkg.UnescapeString(s))

	bestLine := ""
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.Join(strings.Fields(line), " "))
		if len([]rune(line)) < 45 {
			continue
		}
		if len([]rune(line)) > len([]rune(bestLine)) {
			bestLine = line
		}
	}
	out := bestLine
	if out == "" {
		whole := strings.Join(strings.Fields(s), " ")
		if len([]rune(whole)) >= 45 {
			out = whole
		}
	}
	if quote != "" && !strings.Contains(out, quote) {
		if out != "" {
			out = out + "\n" + quote
		} else {
			out = quote
		}
	}
	out = strings.TrimSpace(out)
	if len([]rune(out)) > maxRunes {
		out = string([]rune(out)[:maxRunes])
	}
	return out
}
