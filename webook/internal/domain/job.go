package domain

import (
	"time"

	"github.com/robfig/cron/v3"
)

type Job struct {
	Id       int64
	Name     string
	Cron     string
	Executor string
	// 通用的任务的抽象，不知道具体细节，所以搞一个 cfg 字段
	Cfg string

	CancelFunc func() error
}

var parser = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom |
	cron.Month | cron.Dow | cron.Descriptor)

func (j *Job) NextTime() time.Time {
	s, _ := parser.Parse(j.Cron)
	return s.Next(time.Now())
}
