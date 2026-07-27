# -*- coding: utf-8 -*-
"""从 Docker 映射的 MySQL（默认 127.0.0.1:13316 / webook）导出表结构为论文用 Markdown 表格。"""
import sys
from datetime import datetime, timezone

import pymysql

HOST = "127.0.0.1"
PORT = 13316
USER = "root"
PASSWORD = "root"
DATABASE = "webook"

# 论文中表号顺序（可按需调整）
TABLE_ORDER = [
    "users",
    "articles",
    "published_articles",
    "interactives",
    "user_like_bizs",
    "user_collection_bizs",
    "collections",
    "comments",
    "follow_relations",
    "async_sms",
    "content_review_logs",
    "ai_news_digest_items",
    "jobs",
    "published_article_v1",
]

# 每张表前的说明句（冒号后正文；前序自动拼接为「n. 中文表名（表名）：」）
TABLE_INTRO: dict[str, str] = {
    "users": "存储用户账号与登录凭据（邮箱、手机、微信 OpenID/UnionID 等）及个人资料，为认证授权与各业务域提供统一用户主键。",
    "articles": "承载作者侧「制作库」中的草稿与待发布内容，与发布流水线配合，在定稿前与线上库解耦。",
    "published_articles": "存储已上线展示的文章正文与元数据，面向读者高频读取，与制作库通过文章主键对齐。",
    "interactives": "按业务类型与对象 ID 汇总阅读、点赞、收藏等计数，供 Feed、热榜与详情页快速查询。",
    "user_like_bizs": "记录用户对某业务对象的点赞状态，与互动汇总表配合实现幂等与个人维度查询。",
    "user_collection_bizs": "记录用户在某收藏夹下对业务对象的收藏关系，支撑多收藏夹与取消收藏。",
    "collections": "定义用户自定义收藏夹名称与归属，为收藏明细提供上层分组。",
    "comments": "存储评论正文及父子/根评论关系，支撑多级讨论树与按业务对象聚合展示。",
    "follow_relations": "维护用户之间的关注有向边及状态，为信息流推送与社交图谱提供基础数据。",
    "async_sms": "持久化异步短信发送任务、重试策略与状态，支撑验证码等场景的高可用投递。",
    "content_review_logs": "落库内容审核调用结果（是否放行、原因、耗时等），便于审计、抽检与策略调优。",
    "ai_news_digest_items": "存放按批次抓取的资讯条目、外链与摘要文本，支撑定时资讯聚合与前端展示。",
    "jobs": "登记定时任务名称、Cron、下次执行时间与乐观锁版本，供调度器集群安全抢占与执行。",
    "published_article_v1": "历史版本已发布文章快照表，可用于迁移对照或回滚参考；新业务以 published_articles 为准。",
}

TABLE_TITLE_CN = {
    "users": "用户表",
    "articles": "文章制作库表",
    "published_articles": "已发布文章表",
    "interactives": "互动计数汇总表",
    "user_like_bizs": "用户点赞记录表",
    "user_collection_bizs": "用户收藏记录表",
    "collections": "用户收藏夹表",
    "comments": "评论表",
    "follow_relations": "关注关系表",
    "async_sms": "异步短信队列表",
    "content_review_logs": "内容审核日志表",
    "ai_news_digest_items": "AI 资讯摘要条目表",
    "jobs": "定时任务表",
    "published_article_v1": "已发布文章表（历史版本）",
}

# (表名, 字段名) -> 说明；缺省则用 COLUMN_COMMENT 或简单推断
COL_DESC: dict[tuple[str, str], str] = {
    ("users", "id"): "用户主键",
    ("users", "email"): "登录邮箱（唯一）",
    ("users", "password"): "密码（加密存储）",
    ("users", "nickname"): "昵称",
    ("users", "birthday"): "生日（Unix 时间戳）",
    ("users", "about_me"): "个人简介",
    ("users", "phone"): "手机号（唯一）",
    ("users", "wechat_union_id"): "微信 UnionID（唯一）",
    ("users", "wechat_open_id"): "微信 OpenID（唯一）",
    ("users", "ctime"): "创建时间（Unix 时间戳）",
    ("users", "utime"): "更新时间（Unix 时间戳）",
    ("articles", "id"): "文章主键",
    ("articles", "title"): "标题",
    ("articles", "content"): "正文",
    ("articles", "author_id"): "作者用户 ID",
    ("articles", "status"): "状态（草稿/已发布等）",
    ("articles", "ctime"): "创建时间",
    ("articles", "utime"): "更新时间",
    ("published_articles", "id"): "与制作库文章 ID 对齐",
    ("published_articles", "title"): "标题",
    ("published_articles", "content"): "正文",
    ("published_articles", "author_id"): "作者用户 ID",
    ("published_articles", "status"): "发布状态",
    ("published_articles", "ctime"): "创建时间",
    ("published_articles", "utime"): "更新时间",
    ("interactives", "id"): "自增主键",
    ("interactives", "biz_id"): "业务对象 ID",
    ("interactives", "biz"): "业务类型标识",
    ("interactives", "read_cnt"): "阅读计数",
    ("interactives", "collect_cnt"): "收藏计数",
    ("interactives", "like_cnt"): "点赞计数",
    ("interactives", "ctime"): "创建时间",
    ("interactives", "utime"): "更新时间",
    ("user_like_bizs", "id"): "自增主键",
    ("user_like_bizs", "biz_id"): "业务对象 ID",
    ("user_like_bizs", "biz"): "业务类型",
    ("user_like_bizs", "uid"): "用户 ID",
    ("user_like_bizs", "status"): "点赞状态",
    ("user_like_bizs", "ctime"): "创建时间",
    ("user_like_bizs", "utime"): "更新时间",
    ("user_collection_bizs", "id"): "自增主键",
    ("user_collection_bizs", "cid"): "收藏夹 ID",
    ("user_collection_bizs", "biz_id"): "业务对象 ID",
    ("user_collection_bizs", "biz"): "业务类型",
    ("user_collection_bizs", "uid"): "用户 ID",
    ("user_collection_bizs", "ctime"): "创建时间",
    ("user_collection_bizs", "utime"): "更新时间",
    ("collections", "id"): "收藏夹主键",
    ("collections", "name"): "收藏夹名称",
    ("collections", "uid"): "所属用户 ID",
    ("collections", "ctime"): "创建时间",
    ("comments", "id"): "评论主键",
    ("comments", "uid"): "评论用户 ID",
    ("comments", "biz"): "业务类型",
    ("comments", "biz_id"): "业务对象 ID",
    ("comments", "p_id"): "父评论 ID（自关联）",
    ("comments", "root_id"): "根评论 ID",
    ("comments", "ctime"): "创建时间",
    ("comments", "content"): "评论内容",
    ("comments", "utime"): "更新时间",
    ("follow_relations", "id"): "自增主键",
    ("follow_relations", "follower"): "关注者用户 ID",
    ("follow_relations", "followee"): "被关注者用户 ID",
    ("follow_relations", "status"): "关系状态",
    ("follow_relations", "ctime"): "创建时间",
    ("follow_relations", "utime"): "更新时间",
    ("async_sms", "id"): "自增主键",
    ("async_sms", "config"): "发送配置（JSON）",
    ("async_sms", "retry_cnt"): "已重试次数",
    ("async_sms", "retry_max"): "最大重试次数",
    ("async_sms", "status"): "队列状态",
    ("async_sms", "ctime"): "创建时间",
    ("async_sms", "utime"): "更新时间",
    ("content_review_logs", "id"): "自增主键",
    ("content_review_logs", "uid"): "用户 ID",
    ("content_review_logs", "title"): "文章标题快照",
    ("content_review_logs", "allow"): "是否通过审核",
    ("content_review_logs", "provider"): "审核提供方",
    ("content_review_logs", "reason"): "原因说明",
    ("content_review_logs", "error_msg"): "错误信息",
    ("content_review_logs", "latency_ms"): "耗时（毫秒）",
    ("content_review_logs", "content_len"): "内容长度",
    ("content_review_logs", "ctime"): "记录时间",
    ("ai_news_digest_items", "id"): "自增主键",
    ("ai_news_digest_items", "batch_id"): "批次 ID",
    ("ai_news_digest_items", "sort_order"): "展示顺序",
    ("ai_news_digest_items", "hn_id"): "HN 讨论 ID",
    ("ai_news_digest_items", "title"): "标题",
    ("ai_news_digest_items", "url"): "原文链接",
    ("ai_news_digest_items", "score"): "HN 分数",
    ("ai_news_digest_items", "fetched_at"): "抓取时间",
    ("ai_news_digest_items", "summary"): "摘要/正文",
    ("jobs", "id"): "自增主键",
    ("jobs", "cfg"): "任务配置（JSON）",
    ("jobs", "executor"): "执行器标识",
    ("jobs", "name"): "任务名（唯一）",
    ("jobs", "status"): "状态",
    ("jobs", "next_time"): "下次执行时间",
    ("jobs", "cron"): "Cron 表达式",
    ("jobs", "version"): "乐观锁版本",
    ("jobs", "c_time"): "创建时间",
    ("jobs", "u_time"): "更新时间",
    ("published_article_v1", "id"): "文章主键",
    ("published_article_v1", "title"): "标题",
    ("published_article_v1", "author_id"): "作者 ID",
    ("published_article_v1", "status"): "状态",
    ("published_article_v1", "ctime"): "创建时间",
    ("published_article_v1", "utime"): "更新时间",
}


def load_fks(cur, table: str) -> dict[str, str]:
    cur.execute(
        """
        SELECT COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
        FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
        WHERE TABLE_SCHEMA = %s AND TABLE_NAME = %s
          AND REFERENCED_TABLE_NAME IS NOT NULL
        """,
        (DATABASE, table),
    )
    m = {}
    for col, ref_t, ref_c in cur.fetchall():
        m[col] = f"外键→{ref_t}({ref_c})"
    return m


def key_cell(col: str, col_key: str, fk_map: dict[str, str]) -> str:
    if col_key == "PRI":
        return "主键"
    if col in fk_map:
        return fk_map[col]
    if col_key == "UNI":
        return "唯一"
    if col_key == "MUL":
        return "索引"
    return "—"


def null_cell(is_nullable: str) -> str:
    return "是" if is_nullable.upper() == "YES" else "否"


def desc_cell(table: str, col: str, comment: str) -> str:
    if comment and comment.strip():
        return comment.strip()
    return COL_DESC.get((table, col), f"`{col}` 字段")


def main() -> int:
    conn = pymysql.connect(
        host=HOST,
        port=PORT,
        user=USER,
        password=PASSWORD,
        database=DATABASE,
        charset="utf8mb4",
    )
    cur = conn.cursor()
    cur.execute("SHOW TABLES")
    existing = {r[0] for r in cur.fetchall()}
    ordered = [t for t in TABLE_ORDER if t in existing]
    for t in sorted(existing):
        if t not in ordered:
            ordered.append(t)

    lines: list[str] = []
    lines.append("# 核心数据库表结构（自 Docker MySQL 导出）")
    lines.append("")
    lines.append(
        f"> **数据来源**：`{HOST}:{PORT}` / 库 `{DATABASE}`（与 `webook/docker-compose.yaml` 中 `mysql8` 映射一致）。"
    )
    lines.append(
        f"> **导出时间**：{datetime.now(timezone.utc).astimezone().strftime('%Y-%m-%d %H:%M %z')}"
    )
    lines.append("")
    lines.append("排版说明：每张表前为**编号说明句**（与学校示例一致：`序号. 中文表名（物理表名）：职责概述`），其下为**表题**与五列表格。")
    lines.append("")
    lines.append("表格式：**字段名 | 数据类型 | 允许为空 | 主键/外键 | 说明**（第四列在仅有二级索引时标为「索引」，唯一约束标为「唯一」）。")
    lines.append("")
    lines.append("- **允许为空**：「是」表示可为 NULL，「否」表示 NOT NULL。")
    lines.append("- **主键/外键**：以 `INFORMATION_SCHEMA` 为准；MySQL 未声明外键的关联字段不写作外键。")
    lines.append("")

    for i, table in enumerate(ordered, start=1):
        fk_map = load_fks(cur, table)
        cur.execute(
            """
            SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, COLUMN_COMMENT
            FROM INFORMATION_SCHEMA.COLUMNS
            WHERE TABLE_SCHEMA = %s AND TABLE_NAME = %s
            ORDER BY ORDINAL_POSITION
            """,
            (DATABASE, table),
        )
        cols = cur.fetchall()
        if not cols:
            continue
        cn = TABLE_TITLE_CN.get(table, table)
        intro_body = TABLE_INTRO.get(
            table,
            f"支撑业务模块「{table}」的数据持久化，字段含义见下表。",
        )
        lines.append(f"{i}. {cn}（{table}）：{intro_body}")
        lines.append("")
        lines.append(f"**表 4.{i} {cn}（{table}）**")
        lines.append("")
        lines.append("| 字段名 | 数据类型 | 允许为空 | 主键/外键 | 说明 |")
        lines.append("| :--- | :--- | :--- | :--- | :--- |")
        for name, ctype, nullable, ckey, ccomment in cols:
            lines.append(
                "| `{name}` | {ctype} | {nul} | {key} | {desc} |".format(
                    name=name,
                    ctype=ctype,
                    nul=null_cell(nullable),
                    key=key_cell(name, ckey, fk_map),
                    desc=desc_cell(table, name, ccomment or ""),
                )
            )
        lines.append("")

    conn.close()

    out = "\n".join(lines)
    out_path = sys.argv[1] if len(sys.argv) > 1 else "webook/docs/核心数据库表结构-Docker导出.md"
    with open(out_path, "w", encoding="utf-8") as f:
        f.write(out)
    print(out_path)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
