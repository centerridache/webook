package mongo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/event"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMonGo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	monitor := &event.CommandMonitor{
		// 命令开始时调用
		Started: func(ctx context.Context, startedEvent *event.CommandStartedEvent) {
			fmt.Println(startedEvent.Command)
		},
		// 命令成功时调用
		Succeeded: func(ctx context.Context, succeededEvent *event.CommandSucceededEvent) {
			// 打印命令成功事件
			fmt.Println("Command Succeeded:", succeededEvent)
		},
		// 命令失败时调用
		Failed: func(ctx context.Context, errEvent *event.CommandFailedEvent) {
			// 打印命令失败事件
			fmt.Println("Command Failed:", errEvent)
		},
	}
	opts := options.Client().ApplyURI("mongodb://root:example@localhost:27017").SetMonitor(monitor)
	client, err := mongo.Connect(ctx, opts)
	assert.NoError(t, err)

	mdb := client.Database("webook")
	// 文章集合
	col := mdb.Collection("articles")

	res, err := col.InsertOne(ctx, Article{
		Id:      123,
		Title:   "测试文章",
		Content: "测试内容",
		//AuthorId: 12,
		//Status:   1,
		//Ctime:    time.Now().Unix(),
		//Utime:    time.Now().Unix(),
	})
	assert.NoError(t, err)
	// 这个是文档id，也就是 mongodb 里的 _id 字段，不是我们自己的id
	fmt.Printf("inserted id: %v1", res.InsertedID)

	// bson,查询文章
	filter := bson.D{bson.E{Key: "id", Value: 123}}
	var article Article
	err = col.FindOne(ctx, filter).Decode(&article)
	assert.NoError(t, err)
	fmt.Printf("article: %v1", article)

	art := Article{}
	err = col.FindOne(ctx, Article{Id: 123}).Decode(&art)
	if err == mongo.ErrNoDocuments {
		fmt.Println("Article Not Found")
	}
	assert.NoError(t, err)
	fmt.Printf("art: %v1", art)

	// 更新，需要小心更新，确保只更新需要更新的字段，小心零值
	update := bson.D{bson.E{Key: "$set", Value: bson.D{
		bson.E{Key: "title", Value: "更新后的标题"},
		bson.E{Key: "content", Value: "更新后的内容"},
	}}}
	_, err = col.UpdateOne(ctx, filter, update)
	assert.NoError(t, err)

	// 或查询
	or := bson.A{bson.D{bson.E{"id", 123}},
		bson.D{bson.E{"id", 456}}}
	orRes, err := col.Find(ctx, bson.D{bson.E{"$or", or}})
	assert.NoError(t, err)
	var ars []Article
	err = orRes.All(ctx, &ars)
	assert.NoError(t, err)

	// 与查询
	and := bson.A{bson.D{bson.E{"id", 123}},
		bson.D{bson.E{"title", "更新后的标题"}}}
	andRes, err := col.Find(ctx, bson.D{bson.E{"$and", and}})
	assert.NoError(t, err)
	var arts []Article
	err = andRes.All(ctx, &arts)
	assert.NoError(t, err)

	// in 查询
	in := bson.D{bson.E{"id", bson.D{bson.E{"$in", []int64{123, 456}}}}}
	inRes, err := col.Find(ctx, in)
	assert.NoError(t, err)
	var inArts []Article
	err = inRes.All(ctx, &inArts)
	assert.NoError(t, err)

	// 索引
	//indexes, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
	//	Keys:    bson.D{bson.E{Key: "id", Value: 1}},
	//	Options: options.Index().SetUnique(true),
	//})
	idxRes, err := col.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{bson.E{Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{bson.E{Key: "author_id", Value: 1}},
		},
	})
	assert.NoError(t, err)

	fmt.Printf("indexes: %v1", idxRes)
	// 删除
	delRes, err := col.DeleteMany(ctx, filter)
	assert.NoError(t, err)
	fmt.Printf("delRes: %v1", delRes.DeletedCount)

	_, err = col.DeleteMany(ctx, bson.D{})
}

type Article struct {
	Id       int64  `bson:"id,omitempty"`
	Title    string `bson:"title,omitempty"`
	Content  string `bson:"content,omitempty"`
	AuthorId int64  `bson:"author_id,omitempty"`
	Status   uint8  `bson:"status,omitempty"`
	Ctime    int64  `bson:"ctime,omitempty"`
	Utime    int64  `bson:"utime,omitempty"`
}
