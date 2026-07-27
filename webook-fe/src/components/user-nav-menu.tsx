import React, { useState } from 'react';
import { App, Dropdown } from 'antd';
import type { MenuProps } from 'antd';
import { DownOutlined, IdcardOutlined, LogoutOutlined, UserOutlined } from '@ant-design/icons';
import router from 'next/router';
import axios from '@/axios/axios';

const UserNavMenu: React.FC = () => {
    const { message } = App.useApp();
    const [logoutLoading, setLogoutLoading] = useState(false);

    const logout = () => {
        setLogoutLoading(true);
        axios
            .post('/users/logout')
            .then((res) => {
                if (res.status !== 200) {
                    message.error(res.statusText || '退出登录失败');
                    return;
                }
                if (res.data?.code === 0) {
                    localStorage.removeItem('token');
                    localStorage.removeItem('refresh_token');
                    message.success('已退出登录');
                    router.push('/users/login');
                    return;
                }
                message.error(res.data?.msg || '退出登录失败');
            })
            .catch(() => message.error('退出登录失败'))
            .finally(() => setLogoutLoading(false));
    };

    const items: MenuProps['items'] = [
        {
            key: 'profile',
            icon: <IdcardOutlined />,
            label: '我的资料',
            onClick: () => router.push('/users/profile'),
        },
        { type: 'divider' },
        {
            key: 'logout',
            icon: <LogoutOutlined />,
            label: '退出登录',
            danger: true,
            disabled: logoutLoading,
            onClick: () => {
                if (!logoutLoading) logout();
            },
        },
    ];

    return (
        <Dropdown menu={{ items }} trigger={['hover', 'click']} placement="bottomRight">
            <button type="button" className="wb-user-menu" disabled={logoutLoading}>
                <span className="wb-user-menu__avatar" aria-hidden>
                    <UserOutlined />
                </span>
                <span>我的</span>
                <DownOutlined className="wb-user-menu__chev" />
            </button>
        </Dropdown>
    );
};

export default UserNavMenu;
