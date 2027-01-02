import React, { useState, useEffect, useCallback, useRef } from 'react';
import axios from "@/axios/axios";
import { sanitizeRichHtml } from "@/utils/sanitizeHtml";
import { Avatar, Button, Card, Divider, Input, List, Space, Tag, Typography, App, Popconfirm } from "antd";
import { EyeOutlined, LikeOutlined, LikeFilled, StarOutlined, StarFilled, ArrowLeftOutlined, MessageOutlined, UserAddOutlined, UserDeleteOutlined, SendOutlined } from "@ant-design/icons";
import { useRouter } from "next/router";
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';

type CommentVO = {
    id: number;
    uid: number;
    nickname?: string;
    biz: string;
    bizId: number;
    content: string;
    rootComment?: CommentVO;
    parentComment?: CommentVO;
    /** 当前根评论下已加载的扁平回复列表（含多级，按 id 排序） */
    threadReplies?: CommentVO[];
    /** 仅由 /comments/replies 返回推进的游标，绝不从 preview_replies 推导 */
    repliesCursor?: number;
    threadExhausted?: boolean;
    ctime?: string;
    utime?: string;
};

const COMMENT_PAGE_SIZE = 50;
const REPLY_PAGE_SIZE = 20;

const COMMENT_AVATAR_HUES = [262, 221, 199, 168, 142, 12, 330] as const;

function commentAvatarHue(uid: number): number {
    const u = uid > 0 ? uid : 0;
    return COMMENT_AVATAR_HUES[u % COMMENT_AVATAR_HUES.length];
}

function commentDisplayName(item: CommentVO): string {
    return item.nickname?.trim() || (item.uid ? `用户 #${item.uid}` : '匿名');
}

function commentAvatarLetter(item: CommentVO): string {
    const n = item.nickname?.trim();
    if (n) {
        const ch = n.charAt(0);
        return /[\u4e00-\u9fff]/.test(ch) ? ch : ch.toUpperCase();
    }
    return item.uid ? String(item.uid % 10) : '?';
}

function sortCommentsById(arr: CommentVO[]): CommentVO[] {
    return [...arr].sort((a, b) => a.id - b.id);
}

function mergeThreadReplies(prev: CommentVO[], incoming: CommentVO[]): CommentVO[] {
    const m = new Map<number, CommentVO>();
    for (const x of prev) {
        m.set(x.id, x);
    }
    for (const x of incoming) {
        m.set(x.id, x);
    }
    return sortCommentsById(Array.from(m.values()));
}

function repliesUnderParent(parentId: number, flat: CommentVO[]): CommentVO[] {
    return sortCommentsById(flat.filter((r) => (r.parentComment?.id ?? 0) === parentId));
}

/** 被回复者展示：优先昵称，否则 uid，再否则 #id */
function parentReplyLabel(pc?: CommentVO): string {
    if (!pc?.id) return '';
    const n = pc.nickname?.trim();
    if (n) return n;
    if (pc.uid > 0) return `用户 #${pc.uid}`;
    return `#${pc.id}`;
}

type Article = {
    id: number;
    title: string;
    content: string;
    status: number;
    author?: string;
    authorId: number;
    viewerId: number;
    readCnt: number;
    likeCnt: number;
    collectCnt: number;
    liked: boolean;
    collected: boolean;
    followed: boolean;
    isSelf: boolean;
    /** 发表时间（接口 ctime，已按东八区格式化） */
    ctime?: string;
    utime?: string;
};

function normalizeArticle(raw: any): Article {
    const ctimeRaw = raw?.ctime ?? raw?.Ctime ?? '';
    const utimeRaw = raw?.utime ?? raw?.Utime ?? '';
    return {
        ...raw,
        authorId: raw?.authorId ?? raw?.author_id ?? 0,
        viewerId: raw?.viewerId ?? raw?.viewer_id ?? 0,
        followed: raw?.followed ?? false,
        isSelf: raw?.isSelf ?? raw?.is_self ?? false,
        likeCnt: raw?.likeCnt ?? raw?.like_cnt ?? 0,
        readCnt: raw?.readCnt ?? raw?.read_cnt ?? 0,
        collectCnt: raw?.collectCnt ?? raw?.collect_cnt ?? 0,
        ctime: formatServerDateTimeForDisplay(ctimeRaw),
        utime: formatServerDateTimeForDisplay(utimeRaw),
    };
}

function normalizeCommentLeaf(raw: any): CommentVO {
    const rootRaw = raw?.rootComment ?? raw?.root_comment;
    const parentRaw = raw?.parentComment ?? raw?.parent_comment;
    return {
        id: raw?.id ?? 0,
        uid: raw?.uid ?? 0,
        nickname: raw?.nickname ?? '',
        biz: raw?.biz ?? '',
        bizId: raw?.bizId ?? raw?.biz_id ?? 0,
        content: raw?.content ?? '',
        ctime: formatServerDateTimeForDisplay(raw?.ctime ?? raw?.Ctime),
        utime: formatServerDateTimeForDisplay(raw?.utime ?? raw?.Utime),
        rootComment: rootRaw
            ? {
                  id: rootRaw?.id ?? 0,
                  uid: rootRaw?.uid ?? 0,
                  nickname: rootRaw?.nickname ?? '',
                  biz: rootRaw?.biz ?? '',
                  bizId: rootRaw?.bizId ?? rootRaw?.biz_id ?? 0,
                  content: rootRaw?.content ?? '',
                  ctime: formatServerDateTimeForDisplay(rootRaw?.ctime ?? rootRaw?.Ctime),
                  utime: formatServerDateTimeForDisplay(rootRaw?.utime ?? rootRaw?.Utime),
              }
            : undefined,
        parentComment: parentRaw
            ? {
                  id: parentRaw?.id ?? 0,
                  uid: parentRaw?.uid ?? 0,
                  nickname: parentRaw?.nickname ?? '',
                  biz: parentRaw?.biz ?? '',
                  bizId: parentRaw?.bizId ?? parentRaw?.biz_id ?? 0,
                  content: parentRaw?.content ?? '',
                  ctime: formatServerDateTimeForDisplay(parentRaw?.ctime ?? parentRaw?.Ctime),
                  utime: formatServerDateTimeForDisplay(parentRaw?.utime ?? parentRaw?.Utime),
              }
            : undefined,
        threadReplies: [],
        repliesCursor: 0,
        threadExhausted: false,
    };
}

function normalizeComment(raw: any): CommentVO {
    const base = normalizeCommentLeaf(raw);
    return {
        ...base,
        threadReplies: sortCommentsById(
            (raw?.replies ?? raw?.preview_replies ?? []).map((r: any) => normalizeCommentLeaf(r)),
        ),
        repliesCursor: 0,
        threadExhausted: false,
    };
}

function Page() {
    const router = useRouter();
    const { message } = App.useApp();
    const messageRef = useRef(message);
    useEffect(() => { messageRef.current = message; });
    const [data, setData] = useState<Article>();
    const [articleTags, setArticleTags] = useState<Array<{ id: number; name: string }>>([]);
    const [loading, setLoading] = useState(true);
    const [comments, setComments] = useState<CommentVO[]>([]);
    const [commentLoading, setCommentLoading] = useState(false);
    const [commentsHasMore, setCommentsHasMore] = useState(false);
    const [loadingMoreComments, setLoadingMoreComments] = useState(false);
    const [commentSubmitting, setCommentSubmitting] = useState(false);
    const [likePending, setLikePending] = useState(false);
    const [collectPending, setCollectPending] = useState(false);
    const [followPending, setFollowPending] = useState(false);
    const [commentText, setCommentText] = useState('');
    const [replyTo, setReplyTo] = useState<CommentVO | null>(null);
    const commentsRef = useRef<CommentVO[]>([]);
    const commentsReqSeqRef = useRef(0);
    const likePendingRef = useRef(false);
    const collectPendingRef = useRef(false);
    const followPendingRef = useRef(false);
    const loadingRepliesRef = useRef<Set<number>>(new Set());
    const rawId = router.query.id;
    const artID =
        typeof rawId === 'string' ? rawId : Array.isArray(rawId) ? rawId[0] : undefined;
    const parsedArtId = artID ? parseInt(artID, 10) : 0;

    useEffect(() => {
        if (!router.isReady) return;
        if (!artID || !Number.isFinite(parsedArtId) || parsedArtId <= 0) {
            setData(undefined);
            setArticleTags([]);
            setLoading(false);
            return;
        }
        let cancelled = false;
        setLoading(true);
        setData(undefined);
        setArticleTags([]);
        axios.get(`/articles/pub/${parsedArtId}`)
            .then((res) => {
                if (cancelled) return;
                if (res.data?.code !== 0 || !res.data?.data?.id) {
                    setData(undefined);
                    return;
                }
                const art = normalizeArticle(res.data.data);
                setData(art);
                if (art.id > 0) {
                    axios
                        .post('/tags/biz', { biz: 'article', biz_id: art.id, author_id: art.authorId })
                        .then((tr) => {
                            if (cancelled) return;
                            if (tr.data?.code === 0 && Array.isArray(tr.data?.data)) {
                                setArticleTags(tr.data.data);
                            }
                        })
                        .catch(() => {});
                }
            })
            .catch(() => {
                if (cancelled) return;
                setData(undefined);
                messageRef.current.error('加载文章失败');
            })
            .finally(() => {
                if (!cancelled) {
                    setLoading(false);
                }
            });
        return () => {
            cancelled = true;
        };
    }, [router.isReady, artID, parsedArtId]);

    const loadComments = useCallback(() => {
        if (!router.isReady) return;
        if (!artID || !Number.isFinite(parsedArtId) || parsedArtId <= 0) {
            commentsReqSeqRef.current += 1;
            setComments([]);
            setCommentsHasMore(false);
            setCommentLoading(false);
            return;
        }
        const reqSeq = ++commentsReqSeqRef.current;
        setCommentLoading(true);
        axios.post('/comments/list', {
            biz: 'article',
            biz_id: parsedArtId,
            min_id: 0,
            limit: COMMENT_PAGE_SIZE,
        }).then((res) => {
            if (reqSeq !== commentsReqSeqRef.current) return;
            if (res.data?.code !== 0) {
                messageRef.current.error(res.data?.msg || '加载评论失败');
                return;
            }
            const list: CommentVO[] = (res.data?.data ?? []).map((it: any) => normalizeComment(it));
            setComments(list);
            setCommentsHasMore(list.length >= COMMENT_PAGE_SIZE);
        }).catch(() => {
            if (reqSeq !== commentsReqSeqRef.current) return;
            messageRef.current.error('加载评论失败');
        }).finally(() => {
            if (reqSeq === commentsReqSeqRef.current) {
                setCommentLoading(false);
            }
        });
    }, [router.isReady, artID, parsedArtId]);

    const loadMoreComments = () => {
        if (!artID || !Number.isFinite(parsedArtId) || parsedArtId <= 0) return;
        if (loadingMoreComments || !commentsHasMore) return;
        const cur = commentsRef.current;
        if (cur.length === 0) return;
        const minId = cur[cur.length - 1].id;
        if (!minId || minId <= 0) return;

        const reqSeq = commentsReqSeqRef.current;
        setLoadingMoreComments(true);
        axios.post('/comments/list', {
            biz: 'article',
            biz_id: parsedArtId,
            min_id: minId,
            limit: COMMENT_PAGE_SIZE,
        }).then((res) => {
            if (reqSeq !== commentsReqSeqRef.current) return;
            if (res.data?.code !== 0) {
                messageRef.current.error(res.data?.msg || '加载更多评论失败');
                return;
            }
            const more: CommentVO[] = (res.data?.data ?? []).map((it: any) => normalizeComment(it));
            setComments((prev) => {
                const seen = new Set(prev.map((c) => c.id));
                const appended = more.filter((c) => !seen.has(c.id));
                return [...prev, ...appended];
            });
            setCommentsHasMore(more.length >= COMMENT_PAGE_SIZE);
        }).catch(() => {
            if (reqSeq !== commentsReqSeqRef.current) return;
            messageRef.current.error('加载更多评论失败');
        }).finally(() => {
            if (reqSeq === commentsReqSeqRef.current) {
                setLoadingMoreComments(false);
            }
        });
    };

    useEffect(() => {
        setReplyTo(null);
        setComments([]);
        setCommentsHasMore(false);
        setLoadingMoreComments(false);
        loadingRepliesRef.current.clear();
        loadComments();
    }, [artID, loadComments]);

    useEffect(() => {
        commentsRef.current = comments;
    }, [comments]);

    useEffect(() => {
        if (loading || !data || typeof window === 'undefined') return;
        if (window.location.hash === '#comments') {
            const el = document.getElementById('comments');
            if (el) {
                el.scrollIntoView({ behavior: 'smooth', block: 'start' });
            }
        }
    }, [loading, data]);

    const ensureLoggedInForAction = () => {
        if (typeof window !== 'undefined' && !localStorage.getItem('token')) {
            messageRef.current.info('请先登录后再参与点赞、收藏或评论互动');
            router.push('/users/login');
            return false;
        }
        return true;
    };

    const like = () => {
        if (!data || !parsedArtId || parsedArtId <= 0 || likePendingRef.current || !ensureLoggedInForAction()) return;
        const nextLiked = !data.liked;
        likePendingRef.current = true;
        setLikePending(true);
        axios.post('/articles/pub/like', { id: parsedArtId, like: nextLiked })
            .then((res) => {
                if (res.data?.code === 0) {
                    setData((prev) => {
                        if (!prev) return prev;
                        return {
                            ...prev,
                            liked: nextLiked,
                            likeCnt: nextLiked ? prev.likeCnt + 1 : Math.max(prev.likeCnt - 1, 0),
                        };
                    });
                    return;
                }
                messageRef.current.error(res.data?.msg || '操作失败');
            })
            .catch(() => messageRef.current.error('操作失败'))
            .finally(() => {
                likePendingRef.current = false;
                setLikePending(false);
            });
    };

    const collect = () => {
        if (!data || !parsedArtId || parsedArtId <= 0 || collectPendingRef.current || !ensureLoggedInForAction()) return;
        const wasCollected = data.collected;
        const api = wasCollected ? '/articles/pub/cancel_collect' : '/articles/pub/collect';
        collectPendingRef.current = true;
        setCollectPending(true);
        axios.post(api, { id: parsedArtId, cid: 0 })
            .then((res) => {
                if (res.data?.code === 0) {
                    setData((prev) => {
                        if (!prev) return prev;
                        return {
                            ...prev,
                            collected: !wasCollected,
                            collectCnt: wasCollected ? Math.max(prev.collectCnt - 1, 0) : prev.collectCnt + 1,
                        };
                    });
                    messageRef.current.success(wasCollected ? '已取消收藏' : '收藏成功');
                    return;
                }
                messageRef.current.error(res.data?.msg || (wasCollected ? '取消收藏失败' : '收藏失败'));
            })
            .catch(() => messageRef.current.error(wasCollected ? '取消收藏失败' : '收藏失败'))
            .finally(() => {
                collectPendingRef.current = false;
                setCollectPending(false);
            });
    };

    const followAuthor = () => {
        if (!data || followPendingRef.current || !ensureLoggedInForAction()) return;
        if (!data.authorId || data.authorId <= 0) return;
        const wasFollowed = data.followed;
        const api = wasFollowed ? '/articles/pub/cancel_follow' : '/articles/pub/follow';
        followPendingRef.current = true;
        setFollowPending(true);
        axios.post(api, { id: data.authorId })
            .then((res) => {
                if (res.data?.code === 0) {
                    setData((prev) => prev ? { ...prev, followed: !wasFollowed } : prev);
                    messageRef.current.success(wasFollowed ? '已取消关注' : '关注成功');
                    return;
                }
                messageRef.current.error(res.data?.msg || (wasFollowed ? '取消关注失败' : '关注失败'));
            })
            .catch(() => messageRef.current.error(wasFollowed ? '取消关注失败' : '关注失败'))
            .finally(() => {
                followPendingRef.current = false;
                setFollowPending(false);
            });
    };

    const submitComment = () => {
        if (!parsedArtId || parsedArtId <= 0 || commentSubmitting || !ensureLoggedInForAction()) return;
        const content = commentText.trim();
        if (!content) {
            messageRef.current.warning('请输入评论内容');
            return;
        }
        const isReply = Boolean(replyTo);
        setCommentSubmitting(true);
        axios.post('/comments/create', {
            biz: 'article',
            biz_id: parsedArtId,
            content,
            root_comment_id: replyTo?.rootComment?.id ?? replyTo?.id ?? 0,
            parent_comment_id: replyTo?.id ?? 0,
        }).then((res) => {
            if (res.data?.code === 0) {
                messageRef.current.success(isReply ? '回复成功' : '评论成功');
                setCommentText('');
                setReplyTo(null);
                loadComments();
                return;
            }
            messageRef.current.error(res.data?.msg || (isReply ? '回复失败' : '评论失败'));
        }).catch(() => messageRef.current.error(isReply ? '回复失败' : '评论失败'))
            .finally(() => setCommentSubmitting(false));
    };

    const canDeleteComment = (item: CommentVO) => {
        if (!data) return false;
        if (data.isSelf) return true;
        return data.viewerId > 0 && item.uid === data.viewerId;
    };

    const deleteComment = (id: number) => {
        axios.post('/comments/delete', { id })
            .then((res) => {
                if (res.data?.code === 0) {
                    messageRef.current.success('删除成功');
                    loadComments();
                    return;
                }
                messageRef.current.error(res.data?.msg || '删除失败');
            })
            .catch(() => messageRef.current.error('删除评论失败'));
    };

    const loadMoreReplies = (rootId: number) => {
        const top = commentsRef.current.find((c) => c.id === rootId);
        if (!top || loadingRepliesRef.current.has(rootId)) return;
        const cursor = top.repliesCursor ?? 0;
        const reqSeq = commentsReqSeqRef.current;
        loadingRepliesRef.current.add(rootId);
        axios
            .post('/comments/replies', {
                rid: rootId,
                max_id: cursor,
                limit: REPLY_PAGE_SIZE,
            })
            .then((res) => {
                if (reqSeq !== commentsReqSeqRef.current) return;
                if (res.data?.code !== 0) {
                    messageRef.current.error(res.data?.msg || '加载更多回复失败');
                    return;
                }
                const more: CommentVO[] = (res.data?.data ?? []).map((it: any) => normalizeCommentLeaf(it));
                if (more.length === 0) {
                    setComments((prev) =>
                        prev.map((c) => (c.id === rootId ? { ...c, threadExhausted: true } : c)),
                    );
                    messageRef.current.info('没有更多回复');
                    return;
                }
                setComments((prev) =>
                    prev.map((c) => {
                        if (c.id !== rootId) return c;
                        const nextCursor = Math.max(c.repliesCursor ?? 0, ...more.map((r) => r.id));
                        return {
                            ...c,
                            repliesCursor: nextCursor,
                            threadReplies: mergeThreadReplies(c.threadReplies ?? [], more),
                            threadExhausted: more.length < REPLY_PAGE_SIZE,
                        };
                    }),
                );
            })
            .catch(() => {
                if (reqSeq !== commentsReqSeqRef.current) return;
                messageRef.current.error('加载更多回复失败');
            })
            .finally(() => {
                loadingRepliesRef.current.delete(rootId);
            });
    };

    function NestedReplies({ parentId, flat, depth }: { parentId: number; flat: CommentVO[]; depth: number }) {
        const kids = repliesUnderParent(parentId, flat);
        if (!kids.length) return null;
        return (
            <div className={depth > 0 ? 'webook-comment-nested' : undefined}>
                {kids.map((sub) => (
                    <div key={sub.id} className="webook-comment-nested__item">
                        {renderOneComment(sub, { nested: true })}
                        <NestedReplies parentId={sub.id} flat={flat} depth={depth + 1} />
                    </div>
                ))}
            </div>
        );
    }

    function renderOneComment(item: CommentVO, opts: { nested?: boolean; showThreadMore?: boolean }) {
        const hue = commentAvatarHue(item.uid);
        const parentLabel = parentReplyLabel(item.parentComment);
        return (
            <div className={opts.nested ? 'webook-comment-row__inner webook-comment-row__inner--nested' : 'webook-comment-row__inner'}>
                <Avatar
                    size={opts.nested ? 36 : 44}
                    className="webook-comment-avatar"
                    style={{ '--comment-hue': hue } as React.CSSProperties}
                >
                    {commentAvatarLetter(item)}
                </Avatar>
                <div className="webook-comment-row__body">
                    <div className="webook-comment-row__meta">
                        <span className="webook-comment-row__name">{commentDisplayName(item)}</span>
                        {opts.nested && item.parentComment?.id ? (
                            <Tag className="webook-comment-row__reply-tag" bordered={false}>
                                回复 {parentLabel}
                            </Tag>
                        ) : null}
                        <span className="webook-comment-row__time">{item.ctime || ''}</span>
                    </div>
                    <div className="webook-comment-bubble">{item.content}</div>
                    <div className="webook-comment-row__actions">
                        <Button type="text" size="small" className="webook-comment-action" onClick={() => setReplyTo(item)}>
                            回复
                        </Button>
                        {!opts.nested && opts.showThreadMore && !item.threadExhausted ? (
                            <Button type="text" size="small" className="webook-comment-action" onClick={() => loadMoreReplies(item.id)}>
                                更多回复
                            </Button>
                        ) : null}
                        {canDeleteComment(item) ? (
                            <Popconfirm title="确定删除这条评论吗？" okText="删除" cancelText="保留" onConfirm={() => deleteComment(item.id)}>
                                <Button type="text" size="small" danger className="webook-comment-action">
                                    删除
                                </Button>
                            </Popconfirm>
                        ) : null}
                    </div>
                </div>
            </div>
        );
    }

    return (
        <SiteShell maxWidth={820}>
            <div className="wb-read-header">
                <Button type="text" icon={<ArrowLeftOutlined />} className="wb-read-back" onClick={() => router.back()}>
                    返回
                </Button>
                {!loading && data?.status === 2 ? (
                    <Tag color="success" style={{ marginInlineEnd: 0 }}>已发布</Tag>
                ) : null}
            </div>

            {loading ? (
                <WebookLoader centered />
            ) : !data ? (
                <div className="article-view-empty">文章不存在或已删除</div>
            ) : (
                <>
                <Card bordered={false} className="article-view-card" bodyStyle={{ padding: '32px 28px' }}>
                    <Typography>
                        <Typography.Title
                            level={1}
                            style={{
                                fontSize: 'clamp(1.5rem, 4vw, 1.85rem)',
                                lineHeight: 1.35,
                                marginBottom: 12,
                                letterSpacing: '-0.02em',
                            }}
                        >
                            {data.title}
                        </Typography.Title>
                        <Space size={12} wrap className="article-view-meta">
                            {data.authorId > 0 ? (
                                <span
                                    role="button"
                                    tabIndex={0}
                                    onClick={() => router.push(`/authors/view?id=${data.authorId}`)}
                                    onKeyDown={(e) => {
                                        if (e.key === 'Enter') router.push(`/authors/view?id=${data.authorId}`);
                                    }}
                                    style={{ cursor: 'pointer', fontWeight: 500, color: '#4f46e5' }}
                                >
                                    作者：{data.author || `创作者 #${data.authorId}`}
                                </span>
                            ) : (
                                <span>作者：{data.author || '匿名'}</span>
                            )}
                            {data.ctime ? <span>发表：{data.ctime}</span> : null}
                            {data.utime ? <span>更新：{data.utime}</span> : null}
                        </Space>
                        {articleTags.length > 0 ? (
                            <div style={{ marginTop: 10 }}>
                                <Space size={[6, 6]} wrap>
                                    {articleTags.map((tg) => (
                                        <Tag
                                            key={tg.id}
                                            color="blue"
                                            bordered={false}
                                            style={{ cursor: data.authorId > 0 ? 'pointer' : 'default' }}
                                            onClick={() =>
                                                data.authorId > 0 && router.push(`/authors/view?id=${data.authorId}`)
                                            }
                                        >
                                            # {tg.name}
                                        </Tag>
                                    ))}
                                </Space>
                            </div>
                        ) : null}
                        <Divider style={{ margin: '20px 0' }} />
                        <Typography.Paragraph>
                            <div
                                className="article-body"
                                style={{ fontSize: 16, lineHeight: 1.95, color: '#262626' }}
                                dangerouslySetInnerHTML={{ __html: sanitizeRichHtml(data.content) }}
                            />
                        </Typography.Paragraph>
                    </Typography>
                    <Divider style={{ margin: '28px 0 20px' }} />
                    <Space size={14} wrap className="article-view-actions">
                        <Button icon={<EyeOutlined />} type="text" style={{ color: '#64748b' }}>
                            阅读 {data.readCnt}
                        </Button>
                        <Button
                            onClick={like}
                            loading={likePending}
                            disabled={likePending}
                            icon={data.liked ? <LikeFilled style={{ color: '#4f46e5' }} /> : <LikeOutlined />}
                            type={data.liked ? 'default' : 'text'}
                        >
                            点赞 {data.likeCnt}
                        </Button>
                        <Button
                            onClick={collect}
                            loading={collectPending}
                            disabled={collectPending}
                            icon={data.collected ? <StarFilled style={{ color: '#d97706' }} /> : <StarOutlined />}
                            type={data.collected ? 'default' : 'text'}
                        >
                            收藏 {data.collectCnt}
                        </Button>
                        {data.authorId > 0 && !data.isSelf ? (
                            <Button
                                onClick={followAuthor}
                                loading={followPending}
                                disabled={followPending}
                                icon={data.followed ? <UserDeleteOutlined /> : <UserAddOutlined />}
                                type={data.followed ? 'default' : 'text'}
                            >
                                {data.followed ? '已关注' : '关注作者'}
                            </Button>
                        ) : null}
                        {data.isSelf ? (
                            <Tag color="default">这是你的文章，无法关注自己</Tag>
                        ) : null}
                    </Space>
                </Card>
                <Card id="comments" bordered={false} className="article-view-card webook-comments-card" style={{ marginTop: 20 }} bodyStyle={{ padding: 0 }}>
                    <header className="webook-comments-head">
                        <div className="webook-comments-head__left">
                            <div className="webook-comments-head__icon-wrap" aria-hidden>
                                <MessageOutlined className="webook-comments-head__icon" />
                            </div>
                            <div>
                                <Typography.Title level={4} className="webook-comments-head__title">
                                    评论区
                                </Typography.Title>
                                <Typography.Text type="secondary" className="webook-comments-head__sub">
                                    友善发言，理性讨论
                                </Typography.Text>
                            </div>
                        </div>
                        <span className="webook-comments-count" title="评论条数">
                            {comments.length}
                        </span>
                    </header>

                    <div className="webook-comments-composer">
                        {replyTo ? (
                            <div className="comment-reply-tip">
                                <span className="comment-reply-tip__text">
                                    正在回复 <strong>{commentDisplayName(replyTo)}</strong>
                                    <span className="comment-reply-tip__id"> #{replyTo.id}</span>
                                    <span className="comment-reply-tip__preview">{replyTo.content.slice(0, 48)}{replyTo.content.length > 48 ? '…' : ''}</span>
                                </span>
                                <Button type="link" size="small" className="comment-reply-tip__cancel" onClick={() => setReplyTo(null)}>
                                    取消
                                </Button>
                            </div>
                        ) : null}

                        <Input.TextArea
                            className="webook-comments-textarea"
                            rows={4}
                            value={commentText}
                            onChange={(e) => setCommentText(e.target.value)}
                            placeholder={replyTo ? '输入你的回复…' : '友善、清楚地写下你的观点，支持换行'}
                            maxLength={500}
                            showCount={{ formatter: ({ count, maxLength }) => `${count} / ${maxLength}` }}
                        />
                        <div className="webook-comments-composer__actions">
                            <Button type="primary" shape="round" icon={<SendOutlined />} onClick={submitComment} loading={commentSubmitting}>
                                {replyTo ? '发送回复' : '发表评论'}
                            </Button>
                            {replyTo ? (
                                <Button shape="round" onClick={() => setReplyTo(null)}>取消</Button>
                            ) : null}
                        </div>
                    </div>

                    <div className="webook-comments-list-wrap">
                        <List
                            className="webook-comment-list"
                            split={false}
                            loading={
                                commentLoading
                                    ? { spinning: true, indicator: <WebookLoader compact /> }
                                    : false
                            }
                            dataSource={comments}
                            locale={{ emptyText: '还没有评论，来抢沙发吧 ✨' }}
                            renderItem={(item) => {
                                const flat = item.threadReplies ?? [];
                                return (
                                    <List.Item key={item.id} className="webook-comment-row webook-comment-row--root">
                                        <div className="webook-comment-thread">
                                            {renderOneComment(item, { nested: false, showThreadMore: true })}
                                            <NestedReplies parentId={item.id} flat={flat} depth={1} />
                                        </div>
                                    </List.Item>
                                );
                            }}
                        />
                        {commentsHasMore && comments.length > 0 ? (
                            <div style={{ textAlign: 'center', padding: '16px 0 20px' }}>
                                <Button
                                    shape="round"
                                    loading={loadingMoreComments}
                                    onClick={loadMoreComments}
                                >
                                    加载更多评论
                                </Button>
                            </div>
                        ) : null}
                    </div>
                </Card>
                </>
            )}
        </SiteShell>
    );
}

export default Page;
