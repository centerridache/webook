import React, { useEffect, useMemo, useRef, useState } from 'react';
import { App, Empty } from 'antd';
import { ArrowRightOutlined, ReadOutlined } from '@ant-design/icons';
import { useRouter } from 'next/router';
import axios from '@/axios/axios';
import { stripHtmlToText } from '@/utils/sanitizeHtml';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';

type SearchArticleItem = {
    id: number;
    title: string;
    content?: string;
};

const SearchPage = () => {
    const router = useRouter();
    const { message } = App.useApp();
    const [loading, setLoading] = useState(false);
    const [list, setList] = useState<SearchArticleItem[]>([]);
    const [searched, setSearched] = useState(false);
    const [searchError, setSearchError] = useState<string | null>(null);
    const searchSeqRef = useRef(0);

    const keyword = useMemo(() => {
        const raw = router.query.keyword;
        if (typeof raw === 'string') return raw.trim();
        if (Array.isArray(raw) && raw.length > 0) return String(raw[0]).trim();
        return '';
    }, [router.query.keyword]);

    useEffect(() => {
        if (!router.isReady) return;
        const seq = ++searchSeqRef.current;
        if (!keyword) {
            setList([]);
            setSearched(false);
            setSearchError(null);
            setLoading(false);
            return;
        }
        setLoading(true);
        setSearchError(null);
        axios
            .post('/search', { expression: keyword })
            .then((res) => {
                if (seq !== searchSeqRef.current) return;
                if (res.data?.code !== 0) {
                    const errMsg = res.data?.msg || '搜索失败，请稍后重试';
                    setSearchError(errMsg);
                    setList([]);
                    setSearched(false);
                    message.error(errMsg);
                    return;
                }
                const rows = (res.data?.data ?? []) as SearchArticleItem[];
                setList(rows);
                setSearched(true);
            })
            .catch(() => {
                if (seq !== searchSeqRef.current) return;
                const errMsg = '搜索失败，请稍后重试';
                setSearchError(errMsg);
                setList([]);
                setSearched(false);
                message.error(errMsg);
            })
            .finally(() => {
                if (seq === searchSeqRef.current) {
                    setLoading(false);
                }
            });
    }, [keyword, message, router.isReady]);

    return (
        <SiteShell maxWidth={1080}>
            <section className="wb-list-hero">
                <h1>搜索结果</h1>
                <p>
                    {keyword ? (
                        <>
                            关键词：<span className="wb-pill wb-pill--brand">{keyword}</span>
                        </>
                    ) : (
                        '在顶栏搜索框输入关键词后回车'
                    )}
                </p>
            </section>

            {loading ? (
                <div className="wb-state-box">
                    <WebookLoader centered />
                </div>
            ) : !keyword ? (
                <div className="wb-state-box">
                    <Empty description="请输入关键词进行搜索" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                </div>
            ) : searchError ? (
                <div className="wb-state-box">
                    <Empty description={searchError} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                </div>
            ) : searched && list.length === 0 ? (
                <div className="wb-state-box">
                    <Empty description="没有找到相关文章，试试更短或更具体的关键词" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                </div>
            ) : (
                <div className="wb-article-grid">
                    {list.map((item) => (
                        <article
                            key={item.id}
                            className="wb-article-card"
                            onClick={() => router.push(`/articles/view?id=${item.id}`)}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter') router.push(`/articles/view?id=${item.id}`);
                            }}
                            role="button"
                            tabIndex={0}
                        >
                            <div className="wb-article-card__top">
                                <span className="wb-pill wb-pill--hot">
                                    <ReadOutlined /> 命中
                                </span>
                            </div>
                            <h3 className="wb-article-card__title">{item.title || `文章 #${item.id}`}</h3>
                            {item.content ? (
                                <p className="wb-article-card__abstract">{stripHtmlToText(item.content)}</p>
                            ) : null}
                            <span className="wb-featured-card__link" style={{ marginTop: 12 }}>
                                查看详情 <ArrowRightOutlined />
                            </span>
                        </article>
                    ))}
                </div>
            )}
        </SiteShell>
    );
};

export default SearchPage;
