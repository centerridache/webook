import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Badge, Button, Popover, Spin } from 'antd';
import {
    BellOutlined,
    HeartOutlined,
    MessageOutlined,
    UserAddOutlined,
} from '@ant-design/icons';
import { useRouter } from 'next/router';
import axios from '@/axios/axios';
import { formatServerDateTimeForDisplay } from '@/utils/serverTime';

export const NOTICE_READ_EVENT = 'webook:notice-read';

const POLL_INTERVAL_MS = 60_000;

type FeedItemVO = {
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
};

const NoticeBell: React.FC = () => {
    const router = useRouter();
    const [loggedIn, setLoggedIn] = useState(false);
    const [unreadCount, setUnreadCount] = useState(0);
    const [open, setOpen] = useState(false);
    const [previewLoading, setPreviewLoading] = useState(false);
    const [previewItems, setPreviewItems] = useState<FeedItemVO[]>([]);
    const [markingRead, setMarkingRead] = useState(false);

    const mountedRef = useRef(true);
    const unreadReqSeqRef = useRef(0);
    const previewReqSeqRef = useRef(0);

    useEffect(() => {
        mountedRef.current = true;
        setLoggedIn(typeof window !== 'undefined' && Boolean(localStorage.getItem('token')));
        return () => {
            mountedRef.current = false;
        };
    }, []);

    const fetchUnread = useCallback(() => {
        if (typeof window === 'undefined' || !localStorage.getItem('token')) {
            if (mountedRef.current) {
                setLoggedIn(false);
                setUnreadCount(0);
            }
            return;
        }
        const reqSeq = ++unreadReqSeqRef.current;
        axios
            .get('/feed/unread')
            .then((res) => {
                if (!mountedRef.current || reqSeq !== unreadReqSeqRef.current) {
                    return;
                }
                if (res.data?.code === 0) {
                    const count = Number(res.data?.data?.unread_count ?? 0);
                    setUnreadCount(Number.isFinite(count) && count > 0 ? Math.floor(count) : 0);
                }
            })
            .catch(() => {
                // Best-effort unread polling; ignore transient failures silently
            });
    }, []);

    useEffect(() => {
        if (!loggedIn) {
            return;
        }

        fetchUnread();

        const intervalId = window.setInterval(() => {
            if (document.visibilityState === 'visible') {
                fetchUnread();
            }
        }, POLL_INTERVAL_MS);

        const handleVisibilityChange = () => {
            if (document.visibilityState === 'visible') {
                fetchUnread();
            }
        };

        const handleNoticeRead = () => {
            unreadReqSeqRef.current += 1;
            if (mountedRef.current) {
                setUnreadCount(0);
            }
        };

        document.addEventListener('visibilitychange', handleVisibilityChange);
        window.addEventListener(NOTICE_READ_EVENT, handleNoticeRead);

        return () => {
            window.clearInterval(intervalId);
            document.removeEventListener('visibilitychange', handleVisibilityChange);
            window.removeEventListener(NOTICE_READ_EVENT, handleNoticeRead);
        };
    }, [loggedIn, fetchUnread]);

    const fetchPreview = useCallback(() => {
        if (typeof window === 'undefined' || !localStorage.getItem('token')) {
            return;
        }
        const reqSeq = ++previewReqSeqRef.current;
        setPreviewLoading(true);
        axios
            .post('/feed/list', {
                timestamp: 0,
                limit: 5,
                filter: 'notice',
            })
            .then((res) => {
                if (!mountedRef.current || reqSeq !== previewReqSeqRef.current) {
                    return;
                }
                if (res.data?.code && res.data.code !== 0) {
                    setPreviewItems([]);
                    return;
                }
                const items = (res.data?.data?.items ?? []) as FeedItemVO[];
                setPreviewItems(
                    items.map((it) => ({
                        ...it,
                        ctime: formatServerDateTimeForDisplay(it.ctime) || it.ctime,
                    })),
                );
            })
            .catch(() => {
                if (!mountedRef.current || reqSeq !== previewReqSeqRef.current) {
                    return;
                }
                setPreviewItems([]);
            })
            .finally(() => {
                if (mountedRef.current && reqSeq === previewReqSeqRef.current) {
                    setPreviewLoading(false);
                }
            });
    }, []);

    const markAllRead = useCallback(async () => {
        if (typeof window === 'undefined' || !localStorage.getItem('token')) {
            return;
        }
        setMarkingRead(true);
        try {
            const res = await axios.post('/feed/read');
            if (res.data?.code === 0) {
                unreadReqSeqRef.current += 1;
                if (mountedRef.current) {
                    setUnreadCount(0);
                }
                window.dispatchEvent(new CustomEvent(NOTICE_READ_EVENT));
            }
        } catch {
            // Best-effort mark read
        } finally {
            if (mountedRef.current) {
                setMarkingRead(false);
            }
        }
    }, []);

    const markReadBestEffort = useCallback(() => {
        if (unreadCount <= 0) {
            return;
        }
        if (typeof window === 'undefined' || !localStorage.getItem('token')) {
            return;
        }
        unreadReqSeqRef.current += 1;
        setUnreadCount(0);
        window.dispatchEvent(new CustomEvent(NOTICE_READ_EVENT));
        void axios.post('/feed/read').catch(() => {});
    }, [unreadCount]);

    const handleOpenChange = (nextOpen: boolean) => {
        setOpen(nextOpen);
        if (nextOpen) {
            fetchPreview();
        } else {
            previewReqSeqRef.current += 1;
            setPreviewLoading(false);
        }
    };

    const handleItemClick = (item: FeedItemVO) => {
        if (item.type === 'comment_event') {
            markReadBestEffort();
            setOpen(false);
            if (item.article_id) {
                void router.push(`/articles/view?id=${item.article_id}#comments`);
            }
            return;
        }
        if (item.type === 'like_event') {
            markReadBestEffort();
            setOpen(false);
            if (item.article_id) {
                void router.push(`/articles/view?id=${item.article_id}`);
            }
            return;
        }
        if (item.type === 'follow_event') {
            markReadBestEffort();
            setOpen(false);
            if (item.actor_id) {
                void router.push(`/authors/view?id=${item.actor_id}`);
            }
            return;
        }
        setOpen(false);
    };

    const handleViewAll = () => {
        setOpen(false);
        void router.push('/?tab=notice');
    };

    if (!loggedIn) {
        return null;
    }

    const popoverContent = (
        <div className="wb-notice-popover__panel">
            <div className="wb-notice-popover__head">
                <span className="wb-notice-popover__title">互动通知</span>
                <Button
                    type="link"
                    size="small"
                    className="wb-notice-popover__readall"
                    disabled={unreadCount === 0 || markingRead}
                    loading={markingRead}
                    onClick={() => void markAllRead()}
                >
                    全部已读
                </Button>
            </div>
            <div className="wb-notice-popover__body">
                {previewLoading ? (
                    <div className="wb-notice-popover__state">
                        <Spin size="small" />
                    </div>
                ) : previewItems.length === 0 ? (
                    <div className="wb-notice-popover__state">暂无互动提醒</div>
                ) : (
                    <ul className="wb-notice-list">
                        {previewItems.map((item, idx) => {
                            const actorName =
                                item.actor_name?.trim() ||
                                (item.actor_id > 0 ? `用户 #${item.actor_id}` : '有人');
                            const articleTitle = item.article_title?.trim() || '未命名文章';
                            const isComment = item.type === 'comment_event';
                            const isLike = item.type === 'like_event';
                            const snippet = item.comment_snippet?.trim();

                            const summaryText = isComment
                                ? `${actorName} ${item.is_reply ? '回复了你的评论' : '评论了你的文章'}《${articleTitle}》`
                                : isLike
                                ? `${actorName} 赞了你的文章《${articleTitle}》`
                                : `${actorName} 关注了你`;

                            return (
                                <li key={`bell-${item.id}-${item.timestamp}-${idx}`}>
                                    <button
                                        type="button"
                                        className="wb-notice-item"
                                        onClick={() => handleItemClick(item)}
                                    >
                                        <span
                                            className={`wb-notice-item__icon ${
                                                isComment
                                                    ? 'wb-notice-item__icon--comment'
                                                    : isLike
                                                    ? 'wb-notice-item__icon--like'
                                                    : 'wb-notice-item__icon--follow'
                                            }`}
                                            aria-hidden
                                        >
                                            {isComment ? (
                                                <MessageOutlined />
                                            ) : isLike ? (
                                                <HeartOutlined />
                                            ) : (
                                                <UserAddOutlined />
                                            )}
                                        </span>
                                        <span className="wb-notice-item__content">
                                            <span className="wb-notice-item__text">{summaryText}</span>
                                            {isComment && snippet ? (
                                                <span className="wb-notice-item__quote">{snippet}</span>
                                            ) : null}
                                            {item.ctime ? (
                                                <time className="wb-notice-item__time">{item.ctime}</time>
                                            ) : null}
                                        </span>
                                    </button>
                                </li>
                            );
                        })}
                    </ul>
                )}
            </div>
            <div className="wb-notice-popover__foot">
                <Button
                    type="link"
                    size="small"
                    className="wb-notice-popover__all"
                    onClick={handleViewAll}
                >
                    查看全部互动
                </Button>
            </div>
        </div>
    );

    return (
        <Popover
            content={popoverContent}
            trigger="click"
            placement="bottomRight"
            open={open}
            onOpenChange={handleOpenChange}
            overlayClassName="wb-notice-popover"
            overlayInnerStyle={{ padding: 0 }}
        >
            <button
                type="button"
                className="wb-notice-bell"
                aria-label="互动通知"
                aria-expanded={open}
            >
                <Badge count={unreadCount} overflowCount={99} size="small">
                    <BellOutlined />
                </Badge>
            </button>
        </Popover>
    );
};

export default NoticeBell;
