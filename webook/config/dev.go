//go:build !k8s

// 不使用k8s这个编译标签
package config

var Config = config{
	DB: DBConfig{
		//本地连接
		DSN: "root:root@tcp(localhost:13316)/webook",
	},
	Redis: RedisConfig{
		Addr: "localhost:6379",
	},
}
