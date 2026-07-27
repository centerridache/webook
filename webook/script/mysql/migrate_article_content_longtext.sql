-- 将正文列从 BLOB(64KB 上限) 改为 LONGTEXT，避免富文本 + base64 图片被截断
-- 在 webook 库执行一次即可（若表名与 GORM 默认不一致请先 SHOW TABLES; 再改）

USE webook;

ALTER TABLE articles MODIFY COLUMN content LONGTEXT;
ALTER TABLE published_articles MODIFY COLUMN content LONGTEXT;
