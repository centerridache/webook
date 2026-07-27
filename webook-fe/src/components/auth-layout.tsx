import React from 'react';
import Link from 'next/link';
import router from 'next/router';

export type AuthLayoutVariant = 'login' | 'signup';

type AuthLayoutProps = {
    variant: AuthLayoutVariant;
    title: string;
    subtitle: string;
    children: React.ReactNode;
    footer?: React.ReactNode;
};

const BRAND_COPY: Record<AuthLayoutVariant, { headline: string; lead: string; perks: string[] }> = {
    login: {
        headline: '回到你的书桌',
        lead: '登录后继续阅读推荐、管理创作，与读者交流想法。',
        perks: ['个性化文章推荐', '富文本创作与 AI 审核', '评论与资料管理'],
    },
    signup: {
        headline: '加入 WeBook',
        lead: '几分钟完成注册，即可发布文章、积累读者、探索 AI 圈速递。',
        perks: ['邮箱或手机号一键注册', '验证码安全校验', '完成后即可开始创作'],
    },
};

const AuthLayout: React.FC<AuthLayoutProps> = ({ variant, title, subtitle, children, footer }) => {
    const brand = BRAND_COPY[variant];

    return (
        <div className="wb-auth-scene">
            <div className="wb-auth-scene__blobs" aria-hidden>
                <span className="wb-auth-blob wb-auth-blob--1" />
                <span className="wb-auth-blob wb-auth-blob--2" />
                <span className="wb-auth-blob wb-auth-blob--3" />
            </div>
            <div className="wb-auth-scene__grid">
                <aside className="wb-auth-brand">
                    <button type="button" className="wb-auth-brand__logo" onClick={() => router.push('/')}>
                        <span className="wb-auth-brand__mark">W</span>
                        <span>WeBook</span>
                    </button>
                    <h1 className="wb-auth-brand__title">{brand.headline}</h1>
                    <p className="wb-auth-brand__lead">{brand.lead}</p>
                    <ul className="wb-auth-brand__perks">
                        {brand.perks.map((item) => (
                            <li key={item}>{item}</li>
                        ))}
                    </ul>
                    <div className="wb-auth-brand__quote">
                        <p>「好的社区，从一次舒服的登录开始。」</p>
                    </div>
                </aside>

                <div className="wb-auth-panel">
                    <div className="wb-auth-glass">
                        <header className="wb-auth-glass__head">
                            <h2>{title}</h2>
                            <p>{subtitle}</p>
                        </header>
                        {children}
                        {footer ?? (
                            <p className="wb-auth-glass__foot">
                                {variant === 'login' ? (
                                    <>
                                        还没有账号？<Link href="/users/signup">免费注册</Link>
                                    </>
                                ) : (
                                    <>
                                        已有账号？<Link href="/users/login">去登录</Link>
                                    </>
                                )}
                            </p>
                        )}
                    </div>
                </div>
            </div>
        </div>
    );
};

export default AuthLayout;
