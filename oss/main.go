package main

import (
	"fmt"
	"os"
)

func main() {
	cosId := os.Getenv("COS_APP_ID")
	cosKey := os.Getenv("COS_APP_SECRET")

	fmt.Printf("COS_APP_ID 长度: %d\n", len(cosId))
	fmt.Printf("COS_APP_SECRET 长度: %d\n", len(cosKey))

	if len(cosId) > 0 && len(cosKey) > 0 {
		fmt.Println("环境变量已设置")
		fmt.Printf("COS_APP_ID 前10位: %s\n", cosId[:10])
	} else {
		fmt.Println("环境变量未设置或为空")
	}
}
