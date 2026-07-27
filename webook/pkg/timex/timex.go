package timex

import (
	"sync"
	"time"
)

var shanghaiOnce struct {
	once sync.Once
	loc  *time.Location
}

// apiTZ 用于 HTTP JSON 中的时间字符串：统一为东八区并带 RFC3339 偏移（如 +08:00），
// 避免无时区字符串被前端按本地误解析，或与 UTC 字面混用导致固定差 8 小时。
func apiTZ() *time.Location {
	shanghaiOnce.once.Do(func() {
		loc, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			shanghaiOnce.loc = time.FixedZone("CST", 8*3600)
		} else {
			shanghaiOnce.loc = loc
		}
	})
	return shanghaiOnce.loc
}

// FormatAPIDateTime 将时刻格式化为 RFC3339（东八区），例如 2026-05-08T16:30:00+08:00。
func FormatAPIDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(apiTZ()).Format(time.RFC3339)
}
