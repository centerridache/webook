import type { AppProps } from 'next/app';
import Head from 'next/head';
import { App, ConfigProvider, Spin } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import '../styles/globals.css';
import React from 'react';
import WebookLoader from '@/components/webook-loader';
import RouteLoadingOverlay from '@/components/route-loading-overlay';

// 必须在首屏渲染前注册，否则首帧 Spin 仍是默认小圆点；仅浏览器执行（避免 SSR 读 window）
if (typeof window !== 'undefined') {
    Spin.setDefaultIndicator(<WebookLoader compact />);
}

export default function WeBookApp({ Component, pageProps }: AppProps) {
    return (
        <ConfigProvider
            locale={zhCN}
            theme={{
                token: {
                    colorPrimary: '#8b3a2a',
                    colorInfo: '#0d6e5f',
                    colorSuccess: '#0d6e5f',
                    colorWarning: '#b45309',
                    colorError: '#b91c1c',
                    borderRadius: 12,
                    fontFamily: '"Noto Sans SC", "PingFang SC", "Microsoft YaHei", sans-serif',
                    colorBgLayout: '#f3efe8',
                    colorText: '#1a1714',
                    colorTextSecondary: '#6b6459',
                    wireframe: false,
                },
                components: {
                    Button: { controlHeightLG: 48, fontWeight: 600 },
                    Card: { borderRadiusLG: 18, paddingLG: 24 },
                    Input: {
                        activeBorderColor: '#8b3a2a',
                        hoverBorderColor: '#c45c3e',
                    },
                },
            }}
        >
            <App>
                <Head>
                    <title>WeBook · 阅读与创作</title>
                    <meta
                        name="description"
                        content="WeBook 内容社区 — 发现好文章、创作与分享"
                    />
                </Head>
                <RouteLoadingOverlay />
                <Component {...pageProps} />
            </App>
        </ConfigProvider>
    );
}
