//go:build k8s

// 在终端里使用 go build -tags k8s 编译时，才会使用这个配置
// 使用 go build 编译时，会忽略这个配置
// 使用k8s这个编译标签
package config

var Config = config{
	DB: DBConfig{
		//本地连接
		DSN: "root:root@tcp(webook-mysql:13316)/webook?charset=utf8mb4&parseTime=True&loc=Local",
	},
	Redis: RedisConfig{
		Addr: "webook-redis:6379",
	},
}
