import React from 'react';

export type AuthModeTabsProps<T extends string> = {
    value: T;
    onChange: (v: T) => void;
    options: { label: string; value: T }[];
};

function AuthModeTabs<T extends string>({ value, onChange, options }: AuthModeTabsProps<T>) {
    const activeIndex = Math.max(
        0,
        options.findIndex((o) => o.value === value),
    );

    return (
        <div
            className="wb-auth-tabs-shell"
            style={{ '--wb-tab-count': options.length, '--wb-tab-index': activeIndex } as React.CSSProperties}
        >
            <span className="wb-auth-tabs__indicator" aria-hidden />
            <div className="wb-auth-tabs" role="tablist" aria-label="登录方式">
                {options.map((opt) => (
                    <button
                        key={opt.value}
                        type="button"
                        role="tab"
                        aria-selected={value === opt.value}
                        className={`wb-auth-tabs__btn${value === opt.value ? ' is-active' : ''}`}
                        onClick={() => onChange(opt.value)}
                    >
                        {opt.label}
                    </button>
                ))}
            </div>
        </div>
    );
}

export default AuthModeTabs;
