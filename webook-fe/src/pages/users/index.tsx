import React from 'react';
import Link from 'next/link';
import { Typography } from 'antd';

/** Pages Router：勿使用 App Router 的 `metadata` 导出。 */
const UsersIndex = () => (
    <div style={{ padding: 24, maxWidth: 480, margin: '0 auto' }}>
        <Typography.Title level={4}>用户</Typography.Title>
        <Typography.Paragraph>
            <Link href="/users/login">登录</Link>
            {' · '}
            <Link href="/users/signup">注册</Link>
        </Typography.Paragraph>
    </div>
);

export default UsersIndex;
