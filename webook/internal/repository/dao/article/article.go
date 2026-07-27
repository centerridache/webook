package article

//
//import (
//	"context"
//	"fmt"
//	"time"
//
//	"gorm.io/gorm"
//	"gorm.io/gorm/clause"
//)
//
//type ArticleDao interface {
//	Insert(ctx context.Context, art Article) (int64, error)
//	UpdateById(ctx context.Context, article Article) error
//	Sync(ctx context.Context, art Article) (int64, error)
//	Upsert(ctx context.Context, art PublishedArticle) error
//	SyncStatus(ctx context.Context, id int64, author int64, status uint8) error
//}
//
//func NewGORMArticleDao(db *gorm.DB) ArticleDao {
//	return &GORMArticleDao{
//		db: db,
//	}
//}
//
//type GORMArticleDao struct {
//	db *gorm.DB
//}
//
//func (dao *GORMArticleDao) SyncStatus(ctx context.Context, id int64, author int64, status uint8) error {
//	now := time.Now().UnixMilli()
//	return dao.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
//		res := tx.Model(&Article{}).
//			Where("id = ? AND author_id = ?", id, author).
//			Updates(map[string]any{
//				"status": status,
//				"utime":  now,
//			})
//		if res.Error != nil {
//			// 数据库出问题
//			return res.Error
//		}
//		if res.RowsAffected != 1 {
//			// 没有更新到数据，要么ID是错的，要么作者不对
//			return fmt.Errorf("没有更新到数据，可能有人在搞事，操作非自己的文章，uid：%d,id：%d", author, id)
//		}
//		return tx.Model(&Article{}).
//			Where("id = ?", id).
//			Updates(map[string]any{
//				"status": status,
//				"utime":  now,
//			}).Error
//	})
//}
//
//func (dao *GORMArticleDao) Upsert(ctx context.Context, art PublishedArticle) error {
//	// 这是插入
//	now := time.Now().UnixMilli()
//	art.Ctime = now
//	art.Utime = now
//	err := dao.db.Clauses(clause.OnConflict{
//		// SQL 2003 标准
//		// 那些列冲突了
//		//Columns: []clause.Column{{Name: "id"},},
//		// 当冲突时，什么都不做
//		//DoNothing: true,
//		// 当冲突时，更新哪些列
//		// DoUpdates
//		// 数据冲突时，符合where条件的才更新
//		// Where
//		DoUpdates: clause.Assignments(map[string]interface{}{
//			"title":   art.Title,
//			"content": art.Content,
//			"status":  art.Status,
//			"utime":   now,
//		}),
//	}).Create(&art).Error
//	return err
//}
//
//func (dao *GORMArticleDao) Sync(ctx context.Context, art Article) (int64, error) {
//	// 先操作制作库（这个时候是表），在操作线上库（这个也是表）
//	// 开事务
//	// Gorm 帮助我们管理了事务的生命周期
//	// Begin、RollBack、Commit都不需要操作
//	// 闭包
//	var (
//		id = art.Id
//	)
//	err := dao.db.Transaction(func(tx *gorm.DB) error {
//		var err error
//		txDAO := NewGORMArticleDao(tx)
//		if id > 0 {
//			err = txDAO.UpdateById(ctx, art)
//		} else {
//			id, err = txDAO.Insert(ctx, art)
//		}
//		if err != nil {
//			return err
//		}
//
//		// 操作线上库了
//		err = txDAO.Upsert(ctx, PublishedArticle{Article: art})
//		return err
//	})
//	return id, err
//}
//
//func (dao *GORMArticleDao) Insert(ctx context.Context, art Article) (int64, error) {
//	now := time.Now().UnixMilli()
//	art.Ctime = now
//	art.Utime = now
//	err := dao.db.WithContext(ctx).Create(&art).Error
//	return art.Id, err
//}
//
//func (dao *GORMArticleDao) UpdateById(ctx context.Context, art Article) error {
//	now := time.Now().UnixMilli()
//	art.Utime = now
//	// 直接使用 Update 方法，会导致 GORM 忽略零值字段，会用主键进行更新
//	// 可读性很差
//	// dao.db.WithContext(ctx).Update(&art)
//	res := dao.db.WithContext(ctx).Model(&art).
//		Where("id = ? AND author_id = ?", art.Id, art.AuthorId).
//		Updates(map[string]any{
//			"title":   art.Title,
//			"content": art.Content,
//			"status":  art.Status,
//			"utime":   art.Utime,
//		})
//	// res.RowsAffected // 受影响的行数
//	if res.Error != nil {
//		return res.Error
//	}
//	if res.RowsAffected == 0 {
//		return fmt.Errorf("更新失败，可能是创作者非法 id %d,author_id %d",
//			art.Id, art.AuthorId)
//	}
//	return res.Error
//}
//
//// Article 是制作库的
//// 准备在 article 表中准备十万/一百万条数据 author_id 各不相同（部分相同也可以）
//// 准备 author_id = 123 的，插入两百条数据
//// 执行 SELECT * FROM articles WHERE author_id = 123 order by ctime desc
//// 比较两种索引的性能
//type Article struct {
//	Id int64 `gorm:"primary_key,autoIncrement"`
//	// 标题,1024字节
//	Title string `gorm:"type=varchar(1024)"`
//	// 内容,使用BLOB类型存储,可以存储大文本
//	Content string `gorm:"type=BLOB"`
//	// 如何设计索引呢？
//	// 在帖子这里，什么样的查询场景？
//	// 对于作者来说，需要看草稿箱，看到自己的所有文章
//	// SELECT * FROM articles WHERE author_id = ?
//	// 如果按照创建时间的倒序排序，需要索引支持
//	// SELECT * FROM articles WHERE author_id = ? ORDER BY ctime DESC
//	// 单独查询某一篇 SELECT * FROM articles WHERE id = ?
//	// 最佳选择，就是在 author_id 与 ctime 上建立联合索引
//	// 查询接口深入讨论：
//	// - 在 author_id 与 ctime 上建立联合索引
//	// - 单独在author_id上建立索引
//	// 两者的区别：
//	// 作者ID
//	// 普通索引：
//	AuthorId int64 `gorm:"index"`
//	// 联合索引写法：
//	//AuthorId int64 `gorm:"index=aid_ctime"`
//	//Ctime    int64 `gorm:"index=aid_ctime"`
//	Status uint8
//	Ctime  int64
//	Utime  int64
//}
