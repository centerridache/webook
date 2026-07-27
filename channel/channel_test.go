package channel

import (
	"sync"
	"testing"
	"time"
)

func TestChannel(t *testing.T) {
	// 声明一个放int类型的channel
	// 声明了需要初始化，否则会报错
	//var ch chan int
	// 放空结构体，一般用于信号量
	// var chv1 chan struct{}
	// 不带容量的需要小心
	//ch1 := make(chan int)
	// 这种是带容量的，容量固定不会改变
	ch2 := make(chan int, 10)
	ch2 <- 123
	// 关闭channel后，不能再发送数据，否则会panic
	// 关闭channel后，可以继续读, 但是不能写，只能读一次
	close(ch2)
	val, ok := <-ch2
	if !ok {
		t.Error("channel closed")
	}
	println(val)
}

func TestChannelClose(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 123
	close(ch)
	val, ok := <-ch
	t.Log(val, ok)
	//ch <- 456
	val, ok = <-ch
	t.Log(val, ok)
}

type MyStruct struct {
	ch        chan struct{}
	closeOnce sync.Once
}

func (m *MyStruct) close() error {
	// 确保只关闭一次
	m.closeOnce.Do(func() {
		close(m.ch)
	})
	return nil
}

func TestLoopChannel(t *testing.T) {
	ch := make(chan int)
	go func() {
		for i := 0; i < 10; i++ {
			ch <- i
			time.Sleep(time.Millisecond * 100)
		}
		close(ch)
	}()
	for v := range ch {
		t.Log(v)
	}
	t.Log("channel closed")

}

func TestChannelBlock(t *testing.T) {
	ch := make(chan int)
	// 阻塞读取
	val := <-ch
	t.Log(val)
}
