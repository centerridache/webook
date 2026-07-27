package main

import (
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Product struct {
	gorm.Model
	Code  string
	Price uint
}

func main() {
	db, err := gorm.Open(sqlite.Open("test.db"), &gorm.Config{
		DryRun: true,
	})
	if err != nil {
		panic("failed to connect database")
	}

	// Migrate the schema
	// 建表 schema
	db.AutoMigrate(&Product{})

	// Create
	// 创建一个新的 Product 记录
	db.Create(&Product{Code: "D42", Price: 100})

	// Read
	// 读取数据库中的 Product 记录
	var product Product
	db.First(&product, 1)                 // find product with integer primary key
	db.First(&product, "code = ?", "D42") // find product with code D42

	// Update - update product's price to 200
	// 更新数据库中的 Product 记录
	db.Model(&product).Update("Price", 200)
	// Update - update multiple fields
	// 更新数据库中的 Product 记录
	db.Model(&product).Updates(Product{Price: 200, Code: "F42"}) // non-zero fields
	db.Model(&product).Updates(map[string]interface{}{"Price": 200, "Code": "F42"})

	// Delete - delete product
	// 删除数据库中的 Product 记录
	db.Delete(&product, 1)
}
