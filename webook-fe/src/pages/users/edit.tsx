import React, { useEffect, useState } from 'react';
import { App, Button, Card, DatePicker, Form, Input, Space, Typography } from 'antd';
import { ArrowLeftOutlined, SaveOutlined } from '@ant-design/icons';
import axios from '@/axios/axios';
import dayjs, { Dayjs } from 'dayjs';
import router from 'next/router';
import SiteShell from '@/components/site-shell';
import WebookLoader from '@/components/webook-loader';
import type { Profile } from '@/types/profile';

const { TextArea } = Input;

function EditForm() {
    const { message } = App.useApp();
    const p: Profile = { email: '', phone: '', nickname: '', birthday: '', aboutMe: '' };
    const [data, setData] = useState<Profile>(p);
    const [isLoading, setLoading] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [form] = Form.useForm();

    const onFinish = (values: { nickname?: string; birthday?: Dayjs | null; aboutMe?: string }) => {
        const payload: { nickname?: string; birthday?: string; aboutMe?: string } = {
            nickname: values.nickname,
            aboutMe: values.aboutMe,
        };
        if (values.birthday) {
            payload.birthday = dayjs(values.birthday).format('YYYY-MM-DD');
        }
        setSubmitting(true);
        axios
            .post('/users/edit', payload)
            .then((res) => {
                if (res.status !== 200) {
                    message.error(res.statusText || '保存失败');
                    return;
                }
                if (res.data?.code === 0) {
                    message.success('资料已更新');
                    router.push('/users/profile');
                    return;
                }
                message.error(res.data?.msg || '保存失败');
            })
            .catch(() => message.error('网络异常'))
            .finally(() => setSubmitting(false));
    };

    const onFinishFailed = () => {
        message.warning('请检查表单填写');
    };

    useEffect(() => {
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
    }, [message]);

    useEffect(() => {
        form.setFieldsValue({
            birthday: data.birthday ? dayjs(data.birthday, 'YYYY-MM-DD') : null,
            nickname: data.nickname,
            aboutMe: data.aboutMe,
        });
    }, [data, form]);

    return (
        <SiteShell maxWidth={720} showWrite={false}>
            {isLoading ? (
                <WebookLoader centered />
            ) : (
                <Card className="webook-page-card" bordered={false} title="编辑个人资料">
                    <Typography.Paragraph type="secondary" style={{ marginTop: -8, marginBottom: 20 }}>
                        邮箱与手机号由账号体系管理，如需修改请联系管理员或通过验证流程。
                    </Typography.Paragraph>
                    <Form
                        form={form}
                        name="profile-edit"
                        layout="vertical"
                        onFinish={onFinish}
                        onFinishFailed={onFinishFailed}
                        autoComplete="off"
                        style={{ maxWidth: 560 }}
                    >
                        <Form.Item label="昵称" name="nickname" rules={[{ max: 100, message: '昵称最多100个字符' }]}>
                            <Input placeholder="展示给其他读者的名称" maxLength={100} showCount />
                        </Form.Item>

                        <Form.Item label="邮箱">
                            <Input value={data.email || '-'} disabled />
                        </Form.Item>

                        <Form.Item label="手机号">
                            <Input value={data.phone || '-'} disabled />
                        </Form.Item>

                        <Form.Item label="生日" name="birthday">
                            <DatePicker style={{ width: '100%' }} format="YYYY-MM-DD" placeholder="选择日期" />
                        </Form.Item>

                        <Form.Item label="关于我" name="aboutMe" rules={[{ max: 200, message: '关于我最多200个字符' }]}>
                            <TextArea rows={4} placeholder="一句话介绍自己…" maxLength={200} showCount />
                        </Form.Item>

                        <Form.Item style={{ marginBottom: 0 }}>
                            <Space wrap>
                                <Button
                                    type="primary"
                                    className="webook-edit-btn-save"
                                    htmlType="submit"
                                    icon={<SaveOutlined />}
                                    loading={submitting}
                                >
                                    保存
                                </Button>
                                <Button
                                    className="webook-edit-back-btn"
                                    icon={<ArrowLeftOutlined />}
                                    onClick={() => router.push('/users/profile')}
                                >
                                    返回
                                </Button>
                            </Space>
                        </Form.Item>
                    </Form>
                </Card>
            )}
        </SiteShell>
    );
}

export default EditForm;
