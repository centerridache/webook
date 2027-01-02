import { EditOutlined, EyeOutlined, PlusOutlined, FileTextOutlined } from '@ant-design/icons';
import { Button, Tag, Empty, App, Popconfirm, Typography, Space, List } from 'antd';
import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import axios from '@/axios/axios';
import { stripHtmlToText } from '@/utils/sanitizeHtml';
import { useRouter } from 'next/router';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';

interface ArticleItem {
    id: number;
    title: string;
    status: number;
    abstract: string;
    ctime?: string;
    utime?: string;
}

const statusMap: Record<number, { color: string; label: string }> = {
    1: { color: 'processing', label: '草稿' },
    2: { color: 'success', label: '已发布' },
    3: { color: 'warning', label: '仅自己可见' },
};

const ArticleList = () => {
    const router = useRouter();
    const { message } = App.useApp();
    const [data, setData] = useState<Array<ArticleItem>>([]);
    const [loading, setLoading] = useState(true);

    const loadArticles = useCallback((opts?: { silent?: boolean }) => {
        const silent = opts?.silent === true;
        if (!silent) {
            setLoading(true);
        }
        axios
            .post('/articles/list', { offset: 0, limit: 100 })
            .then((res) => {
                if (res.data?.code !== 0) {
                    message.error(res.data?.msg || '获取文章列表失败');
                    return;
                }
                const rows = (res.data?.data ?? []) as ArticleItem[];
                setData(
                    rows.map((row) => ({
                        ...row,
                        ctime: formatServerDateTimeForDisplay(row.ctime),
                        utime: formatServerDateTimeForDisplay(row.utime),
                    })),
                );
            })
            .catch(() => {
                message.error('获取文章列表失败');
            })
            .finally(() => {
                if (!silent) {
                    setLoading(false);
                }
            });
    }, [message]);

    useEffect(() => {
        loadArticles();
    }, [loadArticles]);

    /** 仅自己可见，与后端 domain.ArticleStatusPrivate 一致 */
    const STATUS_PRIVATE = 3;

    const withdraw = (id: number) => {
        axios
            .post('/articles/withdraw', { id: Number(id) })
            .then((res) => {
                if (res.status !== 200) {
                    message.error(res.statusText || '撤回失败');
                    return;
                }
                if (res.data?.code === 0) {
                    message.success('撤回成功');
                    // 先乐观更新标签，避免等列表接口时误以为没生效
                    setData((prev) =>
                        prev.map((row) =>
                            row.id === id ? { ...row, status: STATUS_PRIVATE } : row,
                        ),
                    );
                    // 不再全屏 loading：静默拉列表与后端对齐（后端已清 Redis 首页缓存）
                    loadArticles({ silent: true });
                    return;
                }
                message.error(res.data?.msg || '撤回失败');
            })
            .catch(() => message.error('撤回失败'));
    };

    return (
        <SiteShell maxWidth={960} showHub={false}>
            <section className="wb-list-hero" aria-labelledby="article-list-heading">
                <h1 id="article-list-heading">创作中心</h1>
                <p>管理草稿与已发布内容；可继续编辑、预览正文，已发布文章支持撤回为「仅自己可见」。</p>
            </section>

            <div className="webook-list-wrap webook-list-loading-anchor webook-article-list-shell">
                {loading ? (
                    <div className="webook-list-loading-overlay" aria-busy="true">
                        <WebookLoader centered />
                    </div>
                ) : null}
                <div className="webook-article-list-header">
                    <Space align="center" size={10}>
                        <span className="webook-article-list-header-label">我的文章</span>
                        <Tag className="webook-article-list-count-tag" bordered={false}>
                            {data.length} 篇
                        </Tag>
                    </Space>
                    <Button
                        type="primary"
                        shape="round"
                        size="large"
                        icon={<PlusOutlined />}
                        className="home-btn-write webook-article-list-new-btn"
                        onClick={() => router.push('/articles/edit')}
                    >
                        写文章
                    </Button>
                </div>
                <List<ArticleItem>
                    className="webook-article-list"
                    itemLayout="vertical"
                    rowKey="id"
                    split={false}
                    loading={false}
                    dataSource={data}
                    pagination={
                        data.length > 10
                            ? {
                                  pageSize: 10,
                                  hideOnSinglePage: true,
                                  showSizeChanger: false,
                                  style: { padding: '0 20px 20px', textAlign: 'right' },
                              }
                            : false
                    }
                    locale={{
                        emptyText: (
                            <Empty
                                className="webook-article-list-empty"
                                image={<FileTextOutlined className="webook-article-list-empty__icon" aria-hidden />}
                                description={
                                    <span>
                                        <Typography.Text type="secondary">还没有文章，</Typography.Text>
                                        <Link href="/articles/edit" className="list-empty-link">
                                            写第一篇吧
                                        </Link>
                                    </span>
                                }
                            />
                        ),
                    }}
                    renderItem={(record) => {
                        const s = statusMap[record.status];
                        return (
                            <List.Item key={record.id} className="webook-article-list-row">
                                <div className="webook-list-title-row">
                                    <span
                                        className="list-article-title"
                                        role="link"
                                        tabIndex={0}
                                        onClick={() => router.push(`/articles/view?id=${record.id}`)}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter' || e.key === ' ') {
                                                e.preventDefault();
                                                router.push(`/articles/view?id=${record.id}`);
                                            }
                                        }}
                                    >
                                        {record.title || '无标题'}
                                    </span>
                                    {s ? (
                                        <Tag className="webook-article-status-tag" color={s.color}>
                                            {s.label}
                                        </Tag>
                                    ) : null}
                                </div>
                                <div className="webook-article-list-body">
                                    {record.ctime || record.utime ? (
                                        <Typography.Paragraph
                                            type="secondary"
                                            className="webook-article-list-times"
                                            style={{ marginBottom: 10, fontSize: 13 }}
                                        >
                                            {record.ctime ? <>发表 {record.ctime}</> : null}
                                            {record.ctime && record.utime ? ' · ' : null}
                                            {record.utime ? <>更新 {record.utime}</> : null}
                                        </Typography.Paragraph>
                                    ) : null}
                                    <div className="list-article-abstract webook-list-abstract-box">
                                        {stripHtmlToText(record.abstract) || '暂无摘要'}
                                    </div>
                                </div>
                                <Space size={10} wrap className="webook-article-list-actions" style={{ marginTop: 14 }}>
                                    <Button
                                        type="default"
                                        shape="round"
                                        icon={<EyeOutlined />}
                                        className="webook-article-list-action-btn"
                                        onClick={() => router.push(`/articles/view?id=${record.id}`)}
                                    >
                                        预览
                                    </Button>
                                    <Button
                                        type="primary"
                                        shape="round"
                                        ghost
                                        icon={<EditOutlined />}
                                        className="list-article-edit-btn webook-article-list-action-btn"
                                        onClick={() => router.push(`/articles/edit?id=${record.id}`)}
                                    >
                                        编辑
                                    </Button>
                                    {record.status === 2 ? (
                                        <Popconfirm
                                            key="withdraw"
                                            title="确定撤回这篇文章吗？"
                                            description="撤回后变为「仅自己可见」，读者将无法从公开入口访问。"
                                            okText="撤回"
                                            cancelText="取消"
                                            onConfirm={() => withdraw(record.id)}
                                        >
                                            <Button shape="round" danger className="webook-article-list-action-btn">
                                                撤回
                                            </Button>
                                        </Popconfirm>
                                    ) : null}
                                </Space>
                            </List.Item>
                        );
                    }}
                />
            </div>
        </SiteShell>
    );
};

export default ArticleList;
