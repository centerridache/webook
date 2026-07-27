package article

type Article struct {
	Id int64 `gorm:"primaryKey,autoIncrement" bson:"id,omitempty"`
	// 标题的长度
	// 正常都不会超过这个长度
	Title   string `gorm:"type=varchar(4096)" bson:"title,omitempty"`
	// LONGTEXT：BLOB 仅 64KB，内嵌 base64 图片的正文会写截断导致发表后图片丢失
	Content string `gorm:"type:longtext" bson:"content,omitempty"`
	// 作者
	AuthorId int64 `gorm:"index" bson:"author_id,omitempty"`
	Status   uint8 `bson:"status,omitempty"`
	Ctime    int64 `bson:"ctime,omitempty"`
	Utime    int64 `bson:"utime,omitempty"`
}

// PublishedArticle 衍生类型，偷个懒
type PublishedArticle Article

// PublishedArticleV1 s3 演示专属
type PublishedArticleV1 struct {
	Id       int64  `gorm:"primaryKey,autoIncrement" bson:"id,omitempty"`
	Title    string `gorm:"type=varchar(4096)" bson:"title,omitempty"`
	AuthorId int64  `gorm:"index" bson:"author_id,omitempty"`
	Status   uint8  `bson:"status,omitempty"`
	Ctime    int64  `bson:"ctime,omitempty"`
	Utime    int64  `bson:"utime,omitempty"`
}

//func (a *Article) BeforeCreate(tx *gorm.DB) (err error) {
//	startTime := time.Now()
//	tx.Set("start_time", startTime)
//	slog.Default().Info("这是 BeforeCreate 钩子函数")
//	return nil
//}
//
//func (a *Article) AfterCreate(tx *gorm.DB) (err error) {
//	// 怎么拿到 BeforeCreate 的 startTime
//	val, _ := tx.Get("start_time")
//	startTime, ok := val.(time.Time)
//	if !ok {
//		return nil
//	}
//	duration := time.Since(startTime)
//	slog.Default().Info("这是 BeforeCreate 钩子函数")
//
//	return nil
//}

//type model struct {
//}

//func (a model) BeforeSave(tx *gorm.DB) (err error) {
//	startTime := time.Now()
//	tx.Set("start_time", startTime)
//	slog.Default().Info("这是 BeforeCreate 钩子函数")
//	return nil
//}
//
//func (a model) AfterSave(tx *gorm.DB) (err error) {
//	// 怎么拿到 BeforeCreate 的 startTime
//	val, _ := tx.Get("start_time")
//	startTime, ok := val.(time.Time)
//	if !ok {
//		return nil
//	}
//	duration := time.Since(startTime)
//	slog.Default().Info("这是 BeforeCreate 钩子函数")
//
//	return nil
//}
