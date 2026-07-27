package domain

import "time"

// 用户领域模型，是DDD中的实体（entity）
type User struct {
	Id       int64
	Email    string
	Nickname string
	Password string
	Phone    string
	AboutMe  string
	// 不使用组合，万一将来还有DingDingInfo，可能有相同字段
	WeChatInfo WeChatInfo
	Ctime      time.Time
	// 生日处理1990-01-01这种日期格式
	Birthday time.Time // 生日

}
