import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { App, Button, Empty, Space } from 'antd';
import {
    ArrowRightOutlined,
    BellOutlined,
    EyeOutlined,
    FireOutlined,
    GlobalOutlined,
    HeartOutlined,
    LikeOutlined,
    MessageOutlined,
    PlusOutlined,
    ReloadOutlined,
    TeamOutlined,
    UserAddOutlined,
} from '@ant-design/icons';
import axios from '@/axios/axios';
import { useRouter } from 'next/router';
import SiteShell from '@/components/site-shell';
import { NOTICE_READ_EVENT } from '@/components/notice-bell';
import WebookLoader from '@/components/webook-loader';
import ReleaseUpdateNotice from '@/components/release-update-notice';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';
import { stripHtmlToText } from '@/utils/sanitizeHtml';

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

type FeedTabMode = 'recommend' | 'following' | 'notice';

interface FeedItemVO {
    id: number;
    type: 'article_event' | 'like_event' | 'follow_event' | 'comment_event' | string;
    ctime: string;
    timestamp: number;
    actor_id: number;
    actor_name: string;
    article_id?: number;
    article_title?: string;
    article_brief?: string;
    comment_snippet?: string;
    is_reply?: boolean;
    read_cnt?: number;
    like_cnt?: number;
    collect_cnt?: number;
}

interface FeedListPayload {
    items: FeedItemVO[];
    next_timestamp: number;
    has_more: boolean;
    followee_count: number;
}

const HomePage = () => {
    const router = useRouter();
    const { message } = App.useApp();
    const [activeTab, setActiveTab] = useState<FeedTabMode>('recommend');

    // 推荐流状态
    const [loading, setLoading] = useState(false);
    const [articles, setArticles] = useState<ArticleItem[]>([]);

    // 关注动态 & 互动提醒状态（Feed 微服务推拉聚合）
    const [feedLoading, setFeedLoading] = useState(false);
    const [feedLoadingMore, setFeedLoadingMore] = useState(false);
    const [feedItems, setFeedItems] = useState<FeedItemVO[]>([]);
    const [feedCursor, setFeedCursor] = useState<number>(0);
    const [feedHasMore, setFeedHasMore] = useState(false);
    const [followeeCount, setFolloweeCount] = useState<number>(0);
    const feedReqSeqRef = useRef(0);

    // 站外 AI 速递状态
    const [digestLoading, setDigestLoading] = useState(false);
    const [digest, setDigest] = useState<DigestPayload | null>(null);

    const fetchRecommendations = useCallback(
        (showToast = false) => {
            setLoading(true);
            return axios
                .post('/articles/recommend', { offset: 0, limit: 12 })
                .then((res) => {
                    if (res.data?.code !== 0) {
                        message.error(res.data?.msg || '加载推荐文章失败');
                        return;
                    }
                    const list = (res.data?.data ?? []) as ArticleItem[];
                    setArticles(
                        list.map((a) => ({
                            ...a,
                            ctime: formatServerDateTimeForDisplay(a.ctime),
                            utime: formatServerDateTimeForDisplay(a.utime),
                        })),
                    );
                    if (showToast) {
                        message.success('已为你优先刷新未读推荐内容');
                    }
                })
                .catch(() => message.error('加载推荐文章失败'))
                .finally(() => setLoading(false));
        },
        [message],
    );

    useEffect(() => {
        setDigestLoading(true);

        const rec = fetchRecommendations(false);

        const dig = axios
            .get('/digest/ai-news')
            .then((res) => {
                const data = res.data?.data as DigestPayload | undefined;
                setDigest(data?.items?.length ? data : null);
            })
            .catch(() => setDigest(null))
            .finally(() => setDigestLoading(false));

        void Promise.allSettled([rec, dig]);
    }, [fetchRecommendations]);

    const loadFeedStream = useCallback(
        async (mode: 'following' | 'notice', cursorTs: number, append: boolean) => {
            const reqSeq = ++feedReqSeqRef.current;
            if (append) {
                setFeedLoadingMore(true);
            } else {
                setFeedLoading(true);
            }
            try {
                const filter = mode === 'following' ? 'article' : 'notice';
                const res = await axios.post('/feed/list', {
                    timestamp: cursorTs,
                    limit: 15,
                    filter,
                });
                if (reqSeq !== feedReqSeqRef.current) {
                    return;
                }
                if (res.data?.code && res.data.code !== 0) {
                    message.error(res.data.msg || '加载动态流失败');
                    return;
                }
                const payload = (res.data?.data ?? {
                    items: [],
                    next_timestamp: 0,
                    has_more: false,
                    followee_count: 0,
                }) as FeedListPayload;

                const normalized = (payload.items ?? []).map((it) => ({
                    ...it,
                    ctime: formatServerDateTimeForDisplay(it.ctime) || it.ctime,
                }));

                setFeedItems((prev) => (append ? [...prev, ...normalized] : normalized));
                setFeedCursor(payload.next_timestamp || 0);
                setFeedHasMore(Boolean(payload.has_more));
                setFolloweeCount(payload.followee_count ?? 0);
            } catch {
                if (reqSeq !== feedReqSeqRef.current) {
                    return;
                }
                message.error('加载动态流失败，请确认 feed 与 follow 服务已启动');
            } finally {
                if (reqSeq === feedReqSeqRef.current) {
                    setFeedLoading(false);
                    setFeedLoadingMore(false);
                }
            }
        },
        [message],
    );

    const [isAnonymousFeed, setIsAnonymousFeed] = useState(false);

    const markNoticesRead = useCallback(() => {
        if (typeof window === 'undefined' || !localStorage.getItem('token')) {
            return;
        }
        window.dispatchEvent(new CustomEvent(NOTICE_READ_EVENT));
        void axios.post('/feed/read').catch(() => {});
    }, []);

    const activateTab = useCallback(
        (tab: FeedTabMode) => {
            feedReqSeqRef.current += 1;
            setActiveTab(tab);
            if (tab === 'following' || tab === 'notice') {
                if (typeof window !== 'undefined' && !localStorage.getItem('token')) {
                    setIsAnonymousFeed(true);
                    setFeedItems([]);
                    setFeedHasMore(false);
                    setFeedLoading(false);
                    setFeedLoadingMore(false);
                    return;
                }
                setIsAnonymousFeed(false);
                setFeedItems([]);
                setFeedCursor(0);
                setFeedHasMore(false);
                if (tab === 'notice') {
                    markNoticesRead();
                }
                void loadFeedStream(tab, 0, false);
            } else {
                setFeedLoading(false);
                setFeedLoadingMore(false);
            }
        },
        [loadFeedStream, markNoticesRead],
    );

    const rawTabQuery = router.query.tab;
    const tabQuery =
        typeof rawTabQuery === 'string'
            ? rawTabQuery
            : Array.isArray(rawTabQuery)
            ? rawTabQuery[0]
            : undefined;
    const lastHandledTabQueryRef = useRef<string | undefined>(undefined);

    useEffect(() => {
        if (!router.isReady) {
            return;
        }
        if (!tabQuery) {
            lastHandledTabQueryRef.current = undefined;
            return;
        }
        if (tabQuery === lastHandledTabQueryRef.current) {
            return;
        }
        lastHandledTabQueryRef.current = tabQuery;
        if (tabQuery === 'notice') {
            activateTab('notice');
        } else if (tabQuery === 'follow' || tabQuery === 'following') {
            activateTab('following');
        } else if (tabQuery === 'recommend') {
            activateTab('recommend');
        }
    }, [router.isReady, tabQuery, activateTab]);

    const handleSwitchTab = (tab: FeedTabMode) => {
        activateTab(tab);
        if (tabQuery) {
            const nextTabQuery =
                tab === 'notice'
                    ? 'notice'
                    : tab === 'following'
                    ? 'follow'
                    : undefined;
            lastHandledTabQueryRef.current = nextTabQuery;
            const nextUrl = nextTabQuery ? `/?tab=${nextTabQuery}` : '/';
            void router.replace(nextUrl, undefined, { shallow: true });
        }
    };

    const featured = articles[0];
    const rest = useMemo(() => articles.slice(1), [articles]);
    const hasDigest = digestLoading || (digest?.items?.length ?? 0) > 0;

    const openDigest = (url: string) => {
        const trimmed = (url || '').trim();
        if (!/^https?:\/\//i.test(trimmed)) return;
        window.open(trimmed, '_blank', 'noopener,noreferrer');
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
                        <header className="wb-section-head" style={{ flexWrap: 'wrap' }}>
                            <div>
                                <Space size={8} wrap style={{ marginBottom: 8 }}>
                                    <Button
                                        type={activeTab === 'recommend' ? 'primary' : 'default'}
                                        shape="round"
                                        icon={<FireOutlined />}
                                        onClick={() => handleSwitchTab('recommend')}
                                    >
                                        站内推荐
                                    </Button>
                                    <Button
                                        type={activeTab === 'following' ? 'primary' : 'default'}
                                        shape="round"
                                        icon={<TeamOutlined />}
                                        onClick={() => handleSwitchTab('following')}
                                    >
                                        关注动态
                                    </Button>
                                    <Button
                                        type={activeTab === 'notice' ? 'primary' : 'default'}
                                        shape="round"
                                        icon={<BellOutlined />}
                                        onClick={() => handleSwitchTab('notice')}
                                    >
                                        互动动态
                                    </Button>
                                </Space>
                                <p className="wb-section-desc">
                                    {activeTab === 'recommend'
                                        ? '多路召回精选站内文章，点击即可阅读全文'
                                        : activeTab === 'following'
                                        ? `推拉结合关注时间线${followeeCount > 0 ? ` · 已关注 ${followeeCount} 位创作者` : ''}`
                                        : '谁评论、点赞了你的文章或新关注了你'}
                                </p>
                            </div>
                            {activeTab === 'recommend' ? (
                                <Space size={8}>
                                    <Button
                                        size="small"
                                        shape="round"
                                        icon={<ReloadOutlined />}
                                        loading={loading}
                                        onClick={() => void fetchRecommendations(true)}
                                    >
                                        换一批
                                    </Button>
                                    {!loading && articles.length > 0 ? (
                                        <span className="wb-pill wb-pill--brand">{articles.length} 篇</span>
                                    ) : null}
                                </Space>
                            ) : null}
                        </header>

                        {activeTab === 'recommend' ? (
                            loading ? (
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
                                                {stripHtmlToText(featured.abstract || '') || '暂无摘要'}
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
                                                    {stripHtmlToText(item.abstract || '') || '暂无摘要'}
                                                </p>
                                            </article>
                                        ))}
                                    </div>
                                </>
                            )
                        ) : isAnonymousFeed ? (
                            <div className="wb-state-box">
                                <Empty description="登录后即可查看关注创作者的最新动态与互动提醒">
                                    <Button
                                        type="primary"
                                        shape="round"
                                        onClick={() => router.push('/users/login')}
                                    >
                                        去登录
                                    </Button>
                                </Empty>
                            </div>
                        ) : feedLoading ? (
                            <div className="wb-state-box">
                                <WebookLoader centered />
                            </div>
                        ) : feedItems.length === 0 ? (
                            <div className="wb-state-box">
                                <Empty
                                    description={
                                        activeTab === 'following'
                                            ? followeeCount === 0
                                                ? '你还没有关注任何创作者，去推荐流点开文章关注喜欢的作者吧'
                                                : '你关注的创作者近期还没有发布新文章'
                                            : '暂时还没有收到新的评论、点赞或关注提醒'
                                    }
                                >
                                    {activeTab === 'following' ? (
                                        <Button shape="round" onClick={() => handleSwitchTab('recommend')}>
                                            浏览站内推荐
                                        </Button>
                                    ) : null}
                                </Empty>
                            </div>
                        ) : (
                            <>
                                <div className="wb-article-grid">
                                    {feedItems.map((ev, idx) => {
                                        if (ev.type === 'article_event') {
                                            return (
                                                <article
                                                    key={`art-${ev.id}-${ev.article_id}-${idx}`}
                                                    className="wb-article-card"
                                                    onClick={() =>
                                                        ev.article_id && router.push(`/articles/view?id=${ev.article_id}`)
                                                    }
                                                    onKeyDown={(e) => {
                                                        if (e.key === 'Enter' && ev.article_id) {
                                                            router.push(`/articles/view?id=${ev.article_id}`);
                                                        }
                                                    }}
                                                    role="button"
                                                    tabIndex={0}
                                                >
                                                    <div className="wb-article-card__top">
                                                        <span
                                                            className="wb-pill wb-pill--brand"
                                                            onClick={(e) => {
                                                                if (ev.actor_id > 0) {
                                                                    e.stopPropagation();
                                                                    router.push(`/authors/view?id=${ev.actor_id}`);
                                                                }
                                                            }}
                                                            style={{ cursor: ev.actor_id > 0 ? 'pointer' : undefined }}
                                                        >
                                                            {ev.actor_name || `作者 #${ev.actor_id}`} · 发布了新作
                                                        </span>
                                                        {ev.ctime ? (
                                                            <time className="wb-article-card__time">{ev.ctime}</time>
                                                        ) : null}
                                                    </div>
                                                    <h3 className="wb-article-card__title">
                                                        {ev.article_title || `文章 #${ev.article_id}`}
                                                    </h3>
                                                    <p className="wb-article-card__abstract">
                                                        {stripHtmlToText(ev.article_brief || '') || '点击阅读全文'}
                                                    </p>
                                                    <Space
                                                        size={14}
                                                        style={{ marginTop: 12, fontSize: 13, color: 'var(--wb-muted)' }}
                                                    >
                                                        <span>
                                                            <EyeOutlined /> {ev.read_cnt ?? 0}
                                                        </span>
                                                        <span>
                                                            <LikeOutlined /> {ev.like_cnt ?? 0}
                                                        </span>
                                                    </Space>
                                                </article>
                                            );
                                        }

                                        if (ev.type === 'comment_event') {
                                            const snippet = ev.comment_snippet?.trim();
                                            const targetUrl = ev.article_id
                                                ? `/articles/view?id=${ev.article_id}#comments`
                                                : '';
                                            return (
                                                <article
                                                    key={`cmt-${ev.id}-${ev.timestamp}-${idx}`}
                                                    className="wb-article-card"
                                                    onClick={() => {
                                                        if (targetUrl) {
                                                            router.push(targetUrl);
                                                        }
                                                    }}
                                                    onKeyDown={(e) => {
                                                        if (e.key === 'Enter' && targetUrl) {
                                                            router.push(targetUrl);
                                                        }
                                                    }}
                                                    role={targetUrl ? 'button' : undefined}
                                                    tabIndex={targetUrl ? 0 : undefined}
                                                >
                                                    <div className="wb-article-card__top">
                                                        <span className="wb-pill wb-pill--comment">
                                                            <MessageOutlined />{' '}
                                                            {ev.is_reply ? '回复' : '评论'}
                                                        </span>
                                                        {ev.ctime ? (
                                                            <time className="wb-article-card__time">{ev.ctime}</time>
                                                        ) : null}
                                                    </div>
                                                    <h3 className="wb-article-card__title">
                                                        {`${ev.actor_name || `用户 #${ev.actor_id}`} ${
                                                            ev.is_reply ? '回复了你的评论' : '评论了你的文章'
                                                        }`}
                                                    </h3>
                                                    <p className="wb-article-card__abstract">
                                                        《{ev.article_title || '未命名文章'}》
                                                    </p>
                                                    {snippet ? (
                                                        <blockquote className="wb-feed-comment-quote">
                                                            {snippet}
                                                        </blockquote>
                                                    ) : null}
                                                </article>
                                            );
                                        }

                                        const isLike = ev.type === 'like_event';
                                        const canNavigate =
                                            (isLike && Boolean(ev.article_id)) ||
                                            (!isLike && ev.actor_id > 0);
                                        const navigateNotice = () => {
                                            if (isLike && ev.article_id) {
                                                router.push(`/articles/view?id=${ev.article_id}`);
                                            } else if (!isLike && ev.actor_id > 0) {
                                                router.push(`/authors/view?id=${ev.actor_id}`);
                                            }
                                        };
                                        return (
                                            <article
                                                key={`ntc-${ev.id}-${ev.timestamp}-${idx}`}
                                                className="wb-article-card"
                                                onClick={navigateNotice}
                                                onKeyDown={(e) => {
                                                    if (e.key === 'Enter' && canNavigate) {
                                                        navigateNotice();
                                                    }
                                                }}
                                                role={canNavigate ? 'button' : undefined}
                                                tabIndex={canNavigate ? 0 : undefined}
                                            >
                                                <div className="wb-article-card__top">
                                                    <span className="wb-pill wb-pill--hot">
                                                        {isLike ? <HeartOutlined /> : <UserAddOutlined />}{' '}
                                                        {isLike ? '收到点赞' : '新增关注'}
                                                    </span>
                                                    {ev.ctime ? (
                                                        <time className="wb-article-card__time">{ev.ctime}</time>
                                                    ) : null}
                                                </div>
                                                <h3 className="wb-article-card__title">
                                                    {isLike
                                                        ? `${ev.actor_name || `用户 #${ev.actor_id}`} 赞了你的文章`
                                                        : `${ev.actor_name || `用户 #${ev.actor_id}`} 关注了你`}
                                                </h3>
                                                {isLike && ev.article_title ? (
                                                    <p className="wb-article-card__abstract">
                                                        《{ev.article_title}》
                                                    </p>
                                                ) : null}
                                            </article>
                                        );
                                    })}
                                </div>

                                {feedHasMore && feedCursor > 0 ? (
                                    <div style={{ textAlign: 'center', marginTop: 24 }}>
                                        <Button
                                            shape="round"
                                            loading={feedLoadingMore}
                                            onClick={() =>
                                                void loadFeedStream(
                                                    activeTab === 'notice' ? 'notice' : 'following',
                                                    feedCursor,
                                                    true,
                                                )
                                            }
                                        >
                                            加载更早动态
                                        </Button>
                                    </div>
                                ) : null}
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
