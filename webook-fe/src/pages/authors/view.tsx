import React, { useCallback, useEffect, useRef, useState } from 'react';
import { App, Avatar, Button, Card, Divider, Empty, Space, Statistic, Tag, Typography } from 'antd';
import {
    ArrowLeftOutlined,
    EyeOutlined,
    LikeOutlined,
    ReadOutlined,
    StarOutlined,
    TagOutlined,
    UserAddOutlined,
    UserDeleteOutlined,
} from '@ant-design/icons';
import { useRouter } from 'next/router';
import axios from '@/axios/axios';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';
import { stripHtmlToText } from '@/utils/sanitizeHtml';

interface TagItem {
    id: number;
    name: string;
    uid?: number;
}

interface AuthorProfile {
    id: number;
    nickname: string;
    about_me: string;
    ctime: string;
    followers: number;
    followees: number;
    followed: boolean;
    is_self: boolean;
    published_count: number;
    total_reads: number;
    total_likes: number;
    tags: TagItem[];
}

interface AuthorArticleItem {
    id: number;
    title: string;
    abstract: string;
    ctime: string;
    utime: string;
    read_cnt: number;
    like_cnt: number;
    collect_cnt: number;
    tags: TagItem[];
}

const AuthorPublicPage: React.FC = () => {
    const router = useRouter();
    const { message } = App.useApp();
    const rawId = router.query.id;
    const authorIDStr = typeof rawId === 'string' ? rawId : Array.isArray(rawId) ? rawId[0] : undefined;
    const parsedAuthorID = authorIDStr ? parseInt(authorIDStr, 10) : 0;
    const authorID = Number.isFinite(parsedAuthorID) && parsedAuthorID > 0 ? parsedAuthorID : 0;

    const [profileLoading, setProfileLoading] = useState(true);
    const [articlesLoading, setArticlesLoading] = useState(true);
    const [profile, setProfile] = useState<AuthorProfile | null>(null);
    const [selectedTagId, setSelectedTagId] = useState<number>(0);
    const [articles, setArticles] = useState<AuthorArticleItem[]>([]);
    const [total, setTotal] = useState<number>(0);
    const [followLoading, setFollowLoading] = useState(false);
    const articlesReqSeqRef = useRef(0);
    const prevAuthorIdRef = useRef<number>(authorID);

    useEffect(() => {
        if (!router.isReady) {
            return;
        }
        if (!authorID || authorID <= 0) {
            setProfile(null);
            setArticles([]);
            setTotal(0);
            setProfileLoading(false);
            setArticlesLoading(false);
            return;
        }
        let cancelled = false;
        setProfileLoading(true);
        setProfile(null);
        axios
            .get(`/authors/profile?id=${authorID}`)
            .then((res) => {
                if (cancelled) return;
                if (res.data?.code === 0 && res.data?.data) {
                    const p = res.data.data as AuthorProfile;
                    setProfile({
                        ...p,
                        ctime: formatServerDateTimeForDisplay(p.ctime),
                        tags: p.tags ?? [],
                    });
                } else {
                    setProfile(null);
                }
            })
            .catch(() => {
                if (!cancelled) {
                    setProfile(null);
                }
            })
            .finally(() => {
                if (!cancelled) {
                    setProfileLoading(false);
                }
            });
        return () => {
            cancelled = true;
        };
    }, [router.isReady, authorID]);

    const loadArticles = useCallback(
        (uid: number, tagId: number) => {
            if (!uid || uid <= 0) return;
            const reqSeq = ++articlesReqSeqRef.current;
            setArticlesLoading(true);
            axios
                .post('/authors/articles', {
                    author_id: uid,
                    tag_id: tagId,
                    offset: 0,
                    limit: 30,
                })
                .then((res) => {
                    if (reqSeq !== articlesReqSeqRef.current) return;
                    if (res.data?.code !== 0) {
                        message.error(res.data?.msg || '加载创作者作品失败');
                        setArticles([]);
                        setTotal(0);
                        return;
                    }
                    const payload = res.data?.data;
                    const list = (payload?.items ?? []) as AuthorArticleItem[];
                    setArticles(
                        list.map((it) => ({
                            ...it,
                            ctime: formatServerDateTimeForDisplay(it.ctime),
                            utime: formatServerDateTimeForDisplay(it.utime),
                            tags: it.tags ?? [],
                        })),
                    );
                    setTotal(payload?.total ?? list.length);
                })
                .catch(() => {
                    if (reqSeq !== articlesReqSeqRef.current) return;
                    message.error('加载创作者作品失败');
                })
                .finally(() => {
                    if (reqSeq === articlesReqSeqRef.current) {
                        setArticlesLoading(false);
                    }
                });
        },
        [message],
    );

    useEffect(() => {
        if (!router.isReady) {
            return;
        }
        if (prevAuthorIdRef.current !== authorID) {
            prevAuthorIdRef.current = authorID;
            if (selectedTagId !== 0) {
                setSelectedTagId(0);
                return;
            }
        }
        if (!authorID || authorID <= 0) {
            articlesReqSeqRef.current += 1;
            setArticles([]);
            setTotal(0);
            setArticlesLoading(false);
            return;
        }
        loadArticles(authorID, selectedTagId);
    }, [router.isReady, authorID, selectedTagId, loadArticles]);

    const toggleFollow = () => {
        if (!profile || profile.is_self) return;
        const api = profile.followed ? '/articles/pub/cancel_follow' : '/articles/pub/follow';
        setFollowLoading(true);
        axios
            .post(api, { id: profile.id })
            .then((res) => {
                if (res.data?.code === 0) {
                    const nextFollowed = !profile.followed;
                    setProfile((prev) =>
                        prev
                            ? {
                                  ...prev,
                                  followed: nextFollowed,
                                  followers: Math.max(0, prev.followers + (nextFollowed ? 1 : -1)),
                              }
                            : prev,
                    );
                    message.success(nextFollowed ? '关注成功' : '已取消关注');
                    return;
                }
                message.error(res.data?.msg || '操作失败，请先登录');
            })
            .catch(() => message.error('请先登录后再关注创作者'))
            .finally(() => setFollowLoading(false));
    };

    const avatarChar = profile?.nickname?.trim() ? profile.nickname.trim().charAt(0).toUpperCase() : 'W';

    return (
        <SiteShell maxWidth={920}>
            <div style={{ marginBottom: 16 }}>
                <Button type="text" icon={<ArrowLeftOutlined />} onClick={() => router.back()}>
                    返回
                </Button>
            </div>

            {profileLoading ? (
                <WebookLoader centered />
            ) : !profile ? (
                <Card bordered={false}>
                    <Empty description="未找到该创作者或主页暂不可用" />
                </Card>
            ) : (
                <Space direction="vertical" size={20} style={{ width: '100%' }}>
                    <Card bordered={false} className="webook-page-card">
                        <div
                            style={{
                                display: 'flex',
                                justifyContent: 'space-between',
                                alignItems: 'flex-start',
                                flexWrap: 'wrap',
                                gap: 16,
                            }}
                        >
                            <Space size={16} align="start">
                                <Avatar
                                    size={64}
                                    style={{
                                        backgroundColor: '#4f46e5',
                                        fontSize: 24,
                                        fontWeight: 600,
                                    }}
                                >
                                    {avatarChar}
                                </Avatar>
                                <div>
                                    <Space size={10} align="center">
                                        <Typography.Title level={3} style={{ margin: 0 }}>
                                            {profile.nickname}
                                        </Typography.Title>
                                        {profile.is_self ? <Tag color="processing">我的公开主页</Tag> : null}
                                    </Space>
                                    <Typography.Paragraph
                                        type="secondary"
                                        style={{ marginTop: 8, marginBottom: 6, maxWidth: 560 }}
                                    >
                                        {profile.about_me || '这位创作者很专注，暂时还没有写下个人简介。'}
                                    </Typography.Paragraph>
                                    {profile.ctime ? (
                                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                            加入时间：{profile.ctime}
                                        </Typography.Text>
                                    ) : null}
                                </div>
                            </Space>

                            {!profile.is_self ? (
                                <Button
                                    type={profile.followed ? 'default' : 'primary'}
                                    shape="round"
                                    loading={followLoading}
                                    icon={profile.followed ? <UserDeleteOutlined /> : <UserAddOutlined />}
                                    onClick={toggleFollow}
                                >
                                    {profile.followed ? '已关注' : '关注作者'}
                                </Button>
                            ) : (
                                <Button shape="round" onClick={() => router.push('/users/edit')}>
                                    编辑个人资料
                                </Button>
                            )}
                        </div>

                        <Divider style={{ margin: '20px 0 16px' }} />
                        <Space size={36} wrap>
                            <Statistic title="公开作品" value={profile.published_count} prefix={<ReadOutlined />} />
                            <Statistic title="粉丝" value={profile.followers} />
                            <Statistic title="关注" value={profile.followees} />
                            <Statistic title="累计阅读" value={profile.total_reads} />
                            <Statistic title="累计获赞" value={profile.total_likes} />
                        </Space>
                    </Card>

                    <Card
                        bordered={false}
                        className="webook-page-card"
                        title={
                            <Space size={8}>
                                <TagOutlined />
                                <span>作品集（{total}）</span>
                            </Space>
                        }
                    >
                        {profile.tags.length > 0 ? (
                            <div style={{ marginBottom: 20 }}>
                                <Space size={[8, 8]} wrap>
                                    <Tag.CheckableTag
                                        checked={selectedTagId === 0}
                                        onChange={() => setSelectedTagId(0)}
                                    >
                                        全部作品
                                    </Tag.CheckableTag>
                                    {profile.tags.map((t) => (
                                        <Tag.CheckableTag
                                            key={t.id}
                                            checked={selectedTagId === t.id}
                                            onChange={() => setSelectedTagId(t.id)}
                                        >
                                            # {t.name}
                                        </Tag.CheckableTag>
                                    ))}
                                </Space>
                            </div>
                        ) : null}

                        {articlesLoading ? (
                            <WebookLoader centered />
                        ) : articles.length === 0 ? (
                            <Empty
                                description={
                                    selectedTagId > 0
                                        ? '该标签下暂无已发布文章'
                                        : '该创作者暂未公开发表文章'
                                }
                            />
                        ) : (
                            <Space direction="vertical" size={14} style={{ width: '100%' }}>
                                {articles.map((art) => (
                                    <Card
                                        key={art.id}
                                        size="small"
                                        hoverable
                                        onClick={() => router.push(`/articles/view?id=${art.id}`)}
                                        style={{ borderRadius: 12 }}
                                    >
                                        <Typography.Title level={5} style={{ marginTop: 0, marginBottom: 8 }}>
                                            {art.title || '无标题'}
                                        </Typography.Title>
                                        <Typography.Paragraph
                                            type="secondary"
                                            ellipsis={{ rows: 2 }}
                                            style={{ marginBottom: 10 }}
                                        >
                                            {stripHtmlToText(art.abstract || '') || '点击阅读全文'}
                                        </Typography.Paragraph>
                                        <div
                                            style={{
                                                display: 'flex',
                                                justifyContent: 'space-between',
                                                alignItems: 'center',
                                                flexWrap: 'wrap',
                                                gap: 8,
                                            }}
                                        >
                                            <Space size={6} wrap>
                                                {art.tags.map((tg) => (
                                                    <Tag key={tg.id} color="blue" bordered={false}>
                                                        # {tg.name}
                                                    </Tag>
                                                ))}
                                                {art.ctime ? (
                                                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                                        {art.ctime}
                                                    </Typography.Text>
                                                ) : null}
                                            </Space>
                                            <Space size={14} style={{ fontSize: 13, color: '#64748b' }}>
                                                <span>
                                                    <EyeOutlined /> {art.read_cnt}
                                                </span>
                                                <span>
                                                    <LikeOutlined /> {art.like_cnt}
                                                </span>
                                                <span>
                                                    <StarOutlined /> {art.collect_cnt}
                                                </span>
                                            </Space>
                                        </div>
                                    </Card>
                                ))}
                            </Space>
                        )}
                    </Card>
                </Space>
            )}
        </SiteShell>
    );
};

export default AuthorPublicPage;
