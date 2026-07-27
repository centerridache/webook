import React, { useEffect, useRef, useState } from 'react';
import Router from 'next/router';
import WebookLoader from '@/components/webook-loader';

/**
 * 页面间跳转（router.push / Link）时展示与站点一致的 Webook 加载动画。
 */
const RouteLoadingOverlay: React.FC = () => {
    const [visible, setVisible] = useState(false);
    const pendingRef = useRef(0);

    useEffect(() => {
        const bump = (delta: number) => {
            pendingRef.current = Math.max(0, pendingRef.current + delta);
            setVisible(pendingRef.current > 0);
        };

        const onStart = () => bump(1);
        const onEnd = () => bump(-1);

        Router.events.on('routeChangeStart', onStart);
        Router.events.on('routeChangeComplete', onEnd);
        Router.events.on('routeChangeError', onEnd);

        return () => {
            Router.events.off('routeChangeStart', onStart);
            Router.events.off('routeChangeComplete', onEnd);
            Router.events.off('routeChangeError', onEnd);
        };
    }, []);

    if (!visible) return null;

    return (
        <div className="webook-route-loading-overlay" role="progressbar" aria-busy="true" aria-label="页面加载中">
            <WebookLoader />
        </div>
    );
};

export default RouteLoadingOverlay;
