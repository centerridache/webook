package cronjob

import (
	"log"
	"testing"
	"time"

	cron "github.com/robfig/cron/v3"
)

func TestCronExpression(t *testing.T) {
	expr := cron.New(cron.WithSeconds())
	expr.AddJob("@every 1s", myJob{})
	expr.AddFunc("@every 3s", func() {
		t.Log("每3秒执行一次")
	})
	expr.Start()
	time.Sleep(10 * time.Second)
	// 发出停止信号，expr不会调度新的任务，但是会等待当前任务执行完毕
	stop := expr.Stop()
	<-stop.Done()
}

type myJob struct {
}

func (job myJob) Run() {
	log.Println("myJob.Run")
}
