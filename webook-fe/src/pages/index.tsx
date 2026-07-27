import React, { useEffect, useMemo, useState } from 'react';
import { App, Button, Empty } from 'antd';
import { ArrowRightOutlined, FireOutlined, GlobalOutlined, PlusOutlined } from '@ant-design/icons';
import axios from '@/axios/axios';
import router from 'next/router';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import ReleaseUpdateNotice from '@/components/release-update-notice';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';

interface ArticleItem {
    id: number;
    title: string;
    status: number;
    abstract: string;
    ctime?: string;
    utime?: string;
}

interface DigestItem {
    title: string;
    url: string;
    summary: string;
    score: number;
    hn_id: number;
}

interface DigestPayload {
    batch_id: number;
    items: DigestItem[];
}

function stripHtml(html: string): string {
    return html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
}

const HomePage = () => {
    const { message } = App.useApp();
    const [loading, setLoading] = useState(false);
    const [articles, setArticles] = useState<ArticleItem[]>([]);
    const [digestLoading, setDigestLoading] = useState(false);
    const [digest, setDigest] = useState<DigestPayload | null>(null);

    useEffect(() => {
        setLoading(true);
        setDigestLoading(true);

        const rec = axios
            .post('/articles/recommend', { offset: 0, limit: 30 })
            .then((res) => {
                const list = (res.data?.data ?? []) as ArticleItem[];
                setArticles(
                    list.map((a) => ({
                        ...a,
                        ctime: formatServerDateTimeForDisplay(a.ctime),
                        utime: formatServerDateTimeForDisplay(a.utime),
                    })),
                );
            })
            .catch(() => message.error('加载推荐文章失败'))
            .finally(() => setLoading(false));

        const dig = axios
            .get('/digest/ai-news')
            .then((res) => {
                const data = res.data?.data as DigestPayload | undefined;
                setDigest(data?.items?.length ? data : null);
            })
            .catch(() => setDigest(null))
            .finally(() => setDigestLoading(false));

        void Promise.allSettled([rec, dig]);
    }, [message]);

    const featured = articles[0];
    const rest = useMemo(() => articles.slice(1), [articles]);
    const hasDigest = digestLoading || (digest?.items?.length ?? 0) > 0;

    const openDigest = (url: string) => {
        if (url) window.open(url, '_blank', 'noopener,noreferrer');
    };

    return (
        <SiteShell maxWidth="full">
            <section className="wb-hero">
                <div className="wb-hero__copy">
                    <p className="wb-eyebrow">WeBook · 内容社区</p>
                    <h1 className="wb-hero__title">发现值得慢读的好文章</h1>
                    <p className="wb-hero__lead">
                        站内作者原创与站外 AI 速递同屏呈现。阅读、创作、讨论，都在一张干净的书桌上完成。
                    </p>
                    <div className="wb-hero__cta">
                        <Button
                            type="primary"
                            size="large"
                            icon={<PlusOutlined />}
                            className="wb-btn wb-btn--write wb-btn--lg"
                            onClick={() => router.push('/articles/edit')}
                        >
                            开始创作
                        </Button>
                        <Button
                            size="large"
                            className="wb-btn wb-btn--outline wb-btn--lg"
                            onClick={() => router.push('/articles/list')}
                        >
                            进入创作中心
                        </Button>
                    </div>
                </div>
                <div className="wb-hero__panel" aria-hidden>
                    <div className="wb-hero__panel-line" />
                    <div className="wb-hero__panel-line wb-hero__panel-line--short" />
                    <div className="wb-hero__panel-badge">今日推荐</div>
                </div>
            </section>

            <div className="wb-home-wrap">
                <ReleaseUpdateNotice />

                <div className={`wb-home-grid ${hasDigest ? 'wb-home-grid--with-aside' : ''}`}>
                    <section className="wb-feed" aria-labelledby="feed-site">
                        <header className="wb-section-head">
                            <div>
                                <h2 id="feed-site" className="wb-section-title">
                                    站内推荐
                                </h2>
                                <p className="wb-section-desc">来自 WeBook 作者，点击即可阅读全文</p>
                            </div>
                            {!loading && articles.length > 0 ? (
                                <span className="wb-pill wb-pill--brand">{articles.length} 篇</span>
                            ) : null}
                        </header>

                        {loading ? (
                            <div className="wb-state-box">
                                <WebookLoader centered />
                            </div>
                        ) : articles.length === 0 ? (
                            <div className="wb-state-box">
                                <Empty description="还没有文章，来写第一篇吧">
                                    <Button
                                        type="primary"
                                        className="wb-btn wb-btn--write"
                                        onClick={() => router.push('/articles/edit')}
                                    >
                                        去创作
                                    </Button>
                                </Empty>
                            </div>
                        ) : (
                            <>
                                {featured ? (
                                    <article
                                        className="wb-featured-card"
                                        onClick={() => router.push(`/articles/view?id=${featured.id}`)}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter') router.push(`/articles/view?id=${featured.id}`);
                                        }}
                                        role="button"
                                        tabIndex={0}
                                    >
                                        <div className="wb-featured-card__meta">
                                            {featured.status === 2 ? (
                                                <span className="wb-pill wb-pill--hot">
                                                    <FireOutlined /> 推荐
                                                </span>
                                            ) : (
                                                <span className="wb-pill">草稿</span>
                                            )}
                                            {featured.ctime ? <time>{featured.ctime}</time> : null}
                                        </div>
                                        <h3 className="wb-featured-card__title">{featured.title || '无标题'}</h3>
                                        <p className="wb-featured-card__abstract">
                                            {stripHtml(featured.abstract || '') || '暂无摘要'}
                                        </p>
                                        <span className="wb-featured-card__link">
                                            阅读全文 <ArrowRightOutlined />
                                        </span>
                                    </article>
                                ) : null}

                                <div className="wb-article-grid">
                                    {rest.map((item) => (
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
                                                {item.status === 2 ? (
                                                    <span className="wb-pill wb-pill--hot">推荐</span>
                                                ) : (
                                                    <span className="wb-pill">草稿</span>
                                                )}
                                                {item.ctime ? (
                                                    <time className="wb-article-card__time">{item.ctime}</time>
                                                ) : null}
                                            </div>
                                            <h3 className="wb-article-card__title">{item.title || '无标题'}</h3>
                                            <p className="wb-article-card__abstract">
                                                {stripHtml(item.abstract || '') || '暂无摘要'}
                                            </p>
                                        </article>
                                    ))}
                                </div>
                            </>
                        )}
                    </section>

                    {hasDigest ? (
                        <aside className="wb-aside" aria-labelledby="feed-digest">
                            <header className="wb-section-head wb-section-head--compact">
                                <div>
                                    <h2 id="feed-digest" className="wb-section-title">
                                        <GlobalOutlined className="wb-section-title__icon" />
                                        每日速递
                                    </h2>
                                    <p className="wb-section-desc">站外 AI 热点摘要</p>
                                </div>
                            </header>

                            {digestLoading ? (
                                <div className="wb-state-box wb-state-box--sm">
                                    <WebookLoader centered />
                                </div>
                            ) : digest?.items?.length ? (
                                <ul className="wb-digest-list">
                                    {digest.items.map((item, idx) => (
                                        <li key={`${digest.batch_id}-${item.hn_id}-${idx}`}>
                                            <button
                                                type="button"
                                                className="wb-digest-item"
                                                onClick={() => openDigest(item.url)}
                                            >
                                                <span className="wb-digest-item__title">{item.title}</span>
                                                {item.summary ? (
                                                    <span className="wb-digest-item__summary">{item.summary}</span>
                                                ) : null}
                                                <span className="wb-digest-item__foot">
                                                    {item.score > 0 ? `HN ${item.score}` : '阅读原文'}
                                                    <ArrowRightOutlined />
                                                </span>
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            ) : null}
                        </aside>
                    ) : null}
                </div>
            </div>
        </SiteShell>
    );
};

export default HomePage;
