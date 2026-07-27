package dao

// AINewsDigestItem 单次定时任务写入的一批速递条目（数据源：Zeli 中文页；url 为原文链接；summary 为列表页展示的部分中文摘要）。
type AINewsDigestItem struct {
	ID        int64  `gorm:"primaryKey,autoIncrement"`
	BatchID   int64  `gorm:"index:idx_ai_news_digest_batch"`
	SortOrder int    `gorm:"column:sort_order"` // 展示顺序 1..N
	HNID      int64  `gorm:"index:idx_ai_news_digest_hn"`
	Title     string `gorm:"type:varchar(512)"`
	URL       string `gorm:"type:varchar(1024)"`
	Summary   string `gorm:"type:text"` // Zeli 卡片内中文摘要（截断存储）
	Score     int
	FetchedAt int64 `gorm:"index"` // 写入时间 unix 毫秒
}

func (AINewsDigestItem) TableName() string {
	return "ai_news_digest_items"
}
