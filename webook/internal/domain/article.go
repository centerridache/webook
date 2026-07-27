package domain

import "time"

type Article struct {
	Id      int64
	Title   string
	Content string
	// 要从用户来
	Author Author
	Status ArticleStatus
	Ctime  time.Time
	Utime  time.Time
}

func (a Article) Abstract() string {
	cs := []rune(a.Content)
	if len(cs) < 100 {
		return a.Content
	}
	return string(cs[:100])
}

type ArticleStatus uint8

const (
	ArticleStatusUnKnown ArticleStatus = iota
	ArticleStatusUnPublished
	ArticleStatusPublished
	ArticleStatusPrivate
	ArticleStatusUnpublished
)

func (s ArticleStatus) ToUint8() uint8 {
	return uint8(s)
}

func (s ArticleStatus) NonPublished() bool {
	return s == ArticleStatusUnKnown
}

func (s ArticleStatus) String() string {
	switch s {
	case ArticleStatusPublished:
		return "Published"
	case ArticleStatusUnPublished:
		return "Publish"
	case ArticleStatusPrivate:
		return "Private"
	case ArticleStatusUnpublished:
		return "Unpublished"
	default:
		return "Unknown"
	}
}

type ArticleStatusV1 struct {
	Val  uint8
	Name string
}

var (
	ArticleStatusV1UnKnown = ArticleStatusV1{Val: 0, Name: "Unknown"}
)

// Author 在帖子这个领域内，本质是一个值对象
type Author struct {
	Id   int64
	Name string
}

//type AuthorV1 struct {
//	article []Article
//}
