package sms

import "context"

// Service 发送短信的抽象
type Service interface {
	Send(ctx context.Context,
		//numbers []string,这个只能进行单发短信
		biz string,
		//tpl string, // 短信模板
		args []string,
		// 为了支持不同的短信供应商，所以这里不传入 appId 和 signature
		//appId string,
		//signature string, 短信签名
		numbers ...string, //可以进行多发短信
	) error
}

type NameArg struct {
	Name string
	Val  string
}
