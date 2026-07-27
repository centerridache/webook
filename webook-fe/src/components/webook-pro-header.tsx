import React from 'react';
import TopSearch from '@/components/top-search';

/**
 * 供 ProLayout `headerContentRender` 使用：把搜索放进顶栏「中间栏」，
 * 不再塞进右侧 actions，避免与「创作中心 / 我的」叠压或抢宽度。
 */
export function renderWebookHeaderMenuWithSearch(
    _props: unknown,
    defaultDom: React.ReactNode,
): React.ReactNode {
    return (
        <div className="webook-header-menu-search-shell">
            <div className="webook-header-menu-ant">{defaultDom}</div>
            <div className="webook-header-search-slot">
                <TopSearch />
            </div>
            <div className="webook-header-menu-rail" aria-hidden />
        </div>
    );
}
