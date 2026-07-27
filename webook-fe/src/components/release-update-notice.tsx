import React from 'react';
import { Alert } from 'antd';
import { NotificationOutlined } from '@ant-design/icons';

/** 首页「今日推荐」更新说明 */
export default function ReleaseUpdateNotice() {
    return (
        <Alert
            className="webook-release-notice"
            type="info"
            showIcon
            icon={<NotificationOutlined />}
            message="更新说明"
            description={
                <ul className="webook-release-notice__list">
                    <li>新增 AI 审核文章发布</li>
                    <li>修复部分已知问题</li>
                    <li>现在用户可以在推荐页看到自己的文章了</li>
                </ul>
            }
        />
    );
}
