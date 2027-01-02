import React from 'react';
import { Button } from 'antd';
import { EditOutlined, ReadOutlined } from '@ant-design/icons';
import router from 'next/router';
import AppLogo from '@/components/app-logo';
import TopSearch from '@/components/top-search';
import NoticeBell from '@/components/notice-bell';
import UserNavMenu from '@/components/user-nav-menu';

export type SiteShellProps = {
    children: React.ReactNode;
    /** 内容区最大宽度 */
    maxWidth?: number | 'full';
    /** 是否显示顶栏「写文章」 */
    showWrite?: boolean;
    /** 是否显示顶栏「创作中心」 */
    showHub?: boolean;
    className?: string;
};

const SiteShell: React.FC<SiteShellProps> = ({
    children,
    maxWidth = 1200,
    showWrite = true,
    showHub = true,
    className = '',
}) => {
    const widthStyle =
        maxWidth === 'full'
            ? undefined
            : { maxWidth: typeof maxWidth === 'number' ? maxWidth : 1200 };

    return (
        <div className={`wb-site ${className}`.trim()}>
                <header className="wb-header">
                    <div className="wb-header__inner">
                        <div className="wb-header__brand">
                            <AppLogo />
                            <nav className="wb-header__nav" aria-label="主导航">
                                <button type="button" className="wb-nav-link" onClick={() => router.push('/')}>
                                    首页
                                </button>
                                {showHub ? (
                                    <button
                                        type="button"
                                        className="wb-nav-link"
                                        onClick={() => router.push('/articles/list')}
                                    >
                                        创作中心
                                    </button>
                                ) : null}
                            </nav>
                        </div>
                        <div className="wb-header__search">
                            <TopSearch />
                        </div>
                        <div className="wb-header__actions">
                            {showWrite ? (
                                <Button
                                    type="primary"
                                    icon={<EditOutlined />}
                                    className="wb-btn wb-btn--write"
                                    onClick={() => router.push('/articles/edit')}
                                >
                                    写文章
                                </Button>
                            ) : null}
                            {showHub ? (
                                <Button
                                    icon={<ReadOutlined />}
                                    className="wb-btn wb-btn--ghost"
                                    onClick={() => router.push('/articles/list')}
                                >
                                    我的文章
                                </Button>
                            ) : null}
                            <NoticeBell />
                            <UserNavMenu />
                        </div>
                    </div>
                </header>
                <main className={`wb-main ${maxWidth === 'full' ? 'wb-main--full' : ''}`} style={widthStyle}>
                    {children}
                </main>
                <footer className="wb-footer">
                    <span>WeBook</span>
                    <span className="wb-footer__dot" aria-hidden>
                        ·
                    </span>
                    <span>阅读与创作</span>
            </footer>
        </div>
    );
};

export default SiteShell;
