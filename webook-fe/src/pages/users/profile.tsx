import React, { useEffect, useState } from 'react';
import { App, Button } from 'antd';
import {
    EditOutlined,
    FileTextOutlined,
    HomeOutlined,
    IdcardOutlined,
    MailOutlined,
    PhoneOutlined,
} from '@ant-design/icons';
import axios from '@/axios/axios';
import router from 'next/router';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import type { Profile } from '@/types/profile';

const emptyProfile: Profile = {
    email: '',
    phone: '',
    nickname: '',
    birthday: '',
    aboutMe: '',
};

function ProfilePage() {
    const { message } = App.useApp();
    const [data, setData] = useState<Profile>(emptyProfile);
    const [isLoading, setLoading] = useState(false);

    const loadProfile = () => {
        setLoading(true);
        axios
            .get('/users/profile')
            .then((res) => {
                const payload = res.data?.data ?? {};
                setData({
                    id: payload.id ?? 0,
                    email: payload.email ?? '',
                    phone: payload.phone ?? '',
                    nickname: payload.nickname ?? '',
                    birthday: payload.birthday ?? '',
                    aboutMe: payload.aboutMe ?? '',
                });
            })
            .catch(() => message.error('加载资料失败'))
            .finally(() => setLoading(false));
    };

    useEffect(() => {
        loadProfile();
    }, [message]);

    useEffect(() => {
        const onRouteChange = () => loadProfile();
        router.events.on('routeChangeComplete', onRouteChange);
        return () => router.events.off('routeChangeComplete', onRouteChange);
    }, []);

    const display = (v: string) => (v?.trim() ? v : '未填写');
    const initial = (data.nickname || data.email || '?').slice(0, 1).toUpperCase();

    return (
        <SiteShell maxWidth={920} showWrite showHub={false}>
            <div className="wb-page-head">
                <Button
                    type="text"
                    icon={<HomeOutlined />}
                    className="wb-back-link"
                    onClick={() => router.push('/')}
                >
                    返回首页
                </Button>
            </div>

            {isLoading ? (
                <div className="wb-state-box">
                    <WebookLoader centered />
                </div>
            ) : (
                <div className="wb-profile">
                    <section className="wb-profile-hero">
                        <div className="wb-profile-hero__avatar" aria-hidden>
                            {initial}
                        </div>
                        <div className="wb-profile-hero__body">
                            <p className="wb-eyebrow">个人主页</p>
                            <h1 className="wb-profile-hero__name">
                                {data.nickname?.trim() || '未设置昵称'}
                            </h1>
                            <p className="wb-profile-hero__bio">
                                {data.aboutMe?.trim() || '写一句「关于我」，让读者更了解你。'}
                            </p>
                            <div className="wb-profile-chips">
                                <span className={`wb-chip ${data.email ? 'wb-chip--ok' : 'wb-chip--warn'}`}>
                                    <MailOutlined /> {data.email ? '邮箱已绑定' : '未绑定邮箱'}
                                </span>
                                <span className={`wb-chip ${data.phone ? 'wb-chip--ok' : 'wb-chip--warn'}`}>
                                    <PhoneOutlined /> {data.phone ? '手机已绑定' : '未绑定手机'}
                                </span>
                                {data.id ? (
                                    <span className="wb-chip">
                                        <IdcardOutlined /> UID {data.id}
                                    </span>
                                ) : null}
                            </div>
                        </div>
                        <div className="wb-profile-hero__actions">
                            <Button
                                type="primary"
                                size="large"
                                icon={<EditOutlined />}
                                className="wb-btn wb-btn--brand wb-btn--lg"
                                onClick={() => router.push('/users/edit')}
                            >
                                编辑资料
                            </Button>
                            <Button
                                size="large"
                                icon={<FileTextOutlined />}
                                className="wb-btn wb-btn--outline wb-btn--lg"
                                onClick={() => router.push('/articles/list')}
                            >
                                创作中心
                            </Button>
                        </div>
                    </section>

                    <div className="wb-profile-grid">
                        <section className="wb-panel">
                            <h2 className="wb-panel__title">
                                <IdcardOutlined /> 账号信息
                            </h2>
                            <dl className="wb-dl">
                                <div className="wb-dl__row">
                                    <dt>昵称</dt>
                                    <dd>{display(data.nickname)}</dd>
                                </div>
                                <div className="wb-dl__row">
                                    <dt>邮箱</dt>
                                    <dd>{display(data.email)}</dd>
                                </div>
                                <div className="wb-dl__row">
                                    <dt>手机</dt>
                                    <dd>{display(data.phone)}</dd>
                                </div>
                                <div className="wb-dl__row">
                                    <dt>生日</dt>
                                    <dd>{display(data.birthday)}</dd>
                                </div>
                            </dl>
                            <p className="wb-panel__hint">
                                邮箱与手机号由注册流程绑定，变更需走验证流程。
                            </p>
                        </section>

                        <section className="wb-panel">
                            <h2 className="wb-panel__title">
                                <FileTextOutlined /> 个人简介
                            </h2>
                            <div
                                className={`wb-profile-about ${data.aboutMe?.trim() ? '' : 'wb-profile-about--empty'}`}
                            >
                                {data.aboutMe?.trim()
                                    ? data.aboutMe
                                    : '还没有简介。去编辑资料，写几句介绍自己吧。'}
                            </div>
                        </section>
                    </div>
                </div>
            )}
        </SiteShell>
    );
}

export default ProfilePage;
