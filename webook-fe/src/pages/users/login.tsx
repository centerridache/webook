import React, { useEffect, useRef, useState } from 'react';
import { App, Button, Form, Input } from 'antd';
import { LockOutlined, MailOutlined, MobileOutlined, SafetyOutlined } from '@ant-design/icons';
import Link from 'next/link';
import { useRouter } from 'next/router';
import axios from '@/axios/axios';
import AuthLayout from '@/components/auth-layout';
import AuthModeTabs from '@/components/auth-mode-tabs';

type LoginMode = 'account' | 'phone' | 'email';

const ICON_MUTED = { color: 'var(--wb-muted)', fontSize: 17 };

const LoginForm: React.FC = () => {
    const { message } = App.useApp();
    const router = useRouter();
    const [mode, setMode] = useState<LoginMode>('account');
    const [pwdSubmitting, setPwdSubmitting] = useState(false);
    const [smsSubmitting, setSmsSubmitting] = useState(false);
    const [emailSubmitting, setEmailSubmitting] = useState(false);
    const [sending, setSending] = useState(false);
    const [countdown, setCountdown] = useState(0);
    const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

    const [pwdForm] = Form.useForm();
    const [smsForm] = Form.useForm();
    const [emailForm] = Form.useForm();

    useEffect(() => {
        return () => {
            if (timerRef.current) {
                clearInterval(timerRef.current);
                timerRef.current = null;
            }
        };
    }, []);

    useEffect(() => {
        setCountdown(0);
        if (timerRef.current) {
            clearInterval(timerRef.current);
            timerRef.current = null;
        }
    }, [mode]);

    useEffect(() => {
        if (!router.isReady) return;
        const m = router.query.mode;
        if (m === 'phone' || m === 'sms') setMode('phone');
        if (m === 'email') setMode('email');
    }, [router.isReady, router.query.mode]);

    const startCountdown = () => {
        if (timerRef.current) clearInterval(timerRef.current);
        setCountdown(60);
        timerRef.current = setInterval(() => {
            setCountdown((prev) => {
                if (prev <= 1) {
                    if (timerRef.current) {
                        clearInterval(timerRef.current);
                        timerRef.current = null;
                    }
                    return 0;
                }
                return prev - 1;
            });
        }, 1000);
    };

    const sendSmsCode = async () => {
        const phone = smsForm.getFieldValue('phone');
        if (!phone) {
            message.warning('请先输入手机号');
            return;
        }
        if (!/^1[3-9]\d{9}$/.test(phone)) {
            message.warning('请输入有效手机号');
            return;
        }
        setSending(true);
        try {
            const resp = await axios.post('/users/login_sms/code/send', { phone });
            if (resp.data?.code === 0 || resp.data?.msg === '发送成功') {
                message.success('验证码已发送，请注意查收短信');
                startCountdown();
            } else if (resp.data?.code === 4) {
                message.warning(resp.data.msg || '发送太频繁，请稍后再试');
            } else {
                message.error(resp.data?.msg || '发送失败，请稍后重试');
            }
        } catch {
            message.error('网络异常，请稍后重试');
        } finally {
            setSending(false);
        }
    };

    const sendEmailLoginCode = async () => {
        const email = emailForm.getFieldValue('email')?.trim();
        if (!email) {
            message.warning('请先输入邮箱');
            return;
        }
        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
            message.warning('请输入有效邮箱');
            return;
        }
        setSending(true);
        try {
            const resp = await axios.post('/users/login_email/code/send', { email });
            if (resp.data?.code === 0 || resp.data?.msg === '发送成功') {
                message.success('验证码已发送，请查收邮件');
                startCountdown();
            } else if (resp.data?.code === 4) {
                message.warning(resp.data.msg || '发送失败');
            } else {
                message.error(resp.data?.msg || '发送失败，请稍后重试');
            }
        } catch {
            message.error('网络异常，请稍后重试');
        } finally {
            setSending(false);
        }
    };

    const onPwdFinish = async (values: { email: string; password: string }) => {
        setPwdSubmitting(true);
        try {
            const resp = await axios.post('/users/login', {
                email: values.email,
                password: values.password,
            });
            const data = resp.data;
            const text = typeof data === 'string' ? data : (data?.msg ?? '');

            if (text === '登录成功') {
                message.success('登录成功');
                router.push('/');
                return;
            }
            if (text === '用户名或密码不对') {
                message.warning('邮箱或密码错误');
                return;
            }
            if (text === '系统错误') {
                message.error('系统错误，请稍后重试');
                return;
            }
            message.warning(text || '登录失败');
        } catch {
            message.error('网络异常，请稍后重试');
        } finally {
            setPwdSubmitting(false);
        }
    };

    const onSmsFinish = async (values: { phone: string; code: string }) => {
        setSmsSubmitting(true);
        try {
            const resp = await axios.post('/users/login_sms', {
                phone: values.phone,
                code: values.code,
            });
            if (resp.data.code === 0) {
                message.success('登录成功');
                router.push('/');
            } else if (resp.data.code === 4) {
                message.warning(resp.data.msg || '验证码有误，请重新输入');
            } else {
                message.error(resp.data.msg || '登录失败，请稍后重试');
            }
        } catch {
            message.error('网络异常，请稍后重试');
        } finally {
            setSmsSubmitting(false);
        }
    };

    const onEmailOtpFinish = async (values: { email: string; code: string }) => {
        setEmailSubmitting(true);
        try {
            const resp = await axios.post('/users/login_email', {
                email: values.email.trim(),
                code: values.code.trim(),
            });
            if (resp.data.code === 0) {
                message.success('登录成功');
                router.push('/');
            } else if (resp.data.code === 4) {
                message.warning(resp.data.msg || '验证码有误');
            } else {
                message.error(resp.data.msg || '登录失败，请稍后重试');
            }
        } catch {
            message.error('网络异常，请稍后重试');
        } finally {
            setEmailSubmitting(false);
        }
    };

    return (
        <AuthLayout
            variant="login"
            title="欢迎回来"
            subtitle="选择一种方式登录你的账号"
            footer={
                <p className="wb-auth-glass__foot">
                    还没有账号？<Link href="/users/signup">免费注册</Link>
                    {' · '}
                    <Link href="/users/login?mode=phone">手机登录</Link>
                </p>
            }
        >
            <AuthModeTabs<LoginMode>
                value={mode}
                onChange={setMode}
                options={[
                    { label: '账密', value: 'account' },
                    { label: '手机', value: 'phone' },
                    { label: '邮箱', value: 'email' },
                ]}
            />

            {mode === 'account' ? (
                <Form
                    form={pwdForm}
                    layout="vertical"
                    requiredMark={false}
                    onFinish={onPwdFinish}
                    autoComplete="off"
                    className="wb-auth-form"
                >
                    <label className="wb-auth-label" htmlFor="login-email">
                        账号（邮箱）
                    </label>
                    <Form.Item
                        name="email"
                        rules={[
                            { required: true, message: '请输入邮箱' },
                            { type: 'email', message: '请输入有效邮箱' },
                        ]}
                    >
                        <Input
                            id="login-email"
                            prefix={<MailOutlined style={ICON_MUTED} />}
                            placeholder="注册时使用的邮箱"
                            autoComplete="username"
                        />
                    </Form.Item>

                    <label className="wb-auth-label" htmlFor="login-password">
                        密码
                    </label>
                    <Form.Item name="password" rules={[{ required: true, message: '请输入密码' }]}>
                        <Input.Password
                            id="login-password"
                            prefix={<LockOutlined style={ICON_MUTED} />}
                            placeholder="请输入密码"
                            autoComplete="current-password"
                        />
                    </Form.Item>

                    <Form.Item style={{ marginBottom: 0 }}>
                        <Button
                            type="primary"
                            htmlType="submit"
                            loading={pwdSubmitting}
                            className="wb-auth-btn-shine"
                        >
                            登录
                        </Button>
                    </Form.Item>
                </Form>
            ) : null}

            {mode === 'phone' ? (
                <Form
                    form={smsForm}
                    layout="vertical"
                    requiredMark={false}
                    onFinish={onSmsFinish}
                    autoComplete="off"
                    className="wb-auth-form"
                >
                    <label className="wb-auth-label">手机号</label>
                    <Form.Item
                        name="phone"
                        rules={[
                            { required: true, message: '请输入手机号' },
                            { pattern: /^1[3-9]\d{9}$/, message: '请输入有效手机号' },
                        ]}
                    >
                        <Input
                            prefix={<MobileOutlined style={ICON_MUTED} />}
                            placeholder="11 位手机号"
                            maxLength={11}
                            autoComplete="tel"
                        />
                    </Form.Item>

                    <label className="wb-auth-label">验证码</label>
                    <div className="wb-auth-otp-row">
                        <Form.Item name="code" rules={[{ required: true, message: '请输入验证码' }]}>
                            <Input
                                prefix={<SafetyOutlined style={ICON_MUTED} />}
                                placeholder="短信验证码"
                                maxLength={8}
                                autoComplete="one-time-code"
                            />
                        </Form.Item>
                        <Button
                            className="wb-auth-btn-otp"
                            onClick={sendSmsCode}
                            loading={sending}
                            disabled={countdown > 0}
                        >
                            {countdown > 0 ? `${countdown}s` : '获取验证码'}
                        </Button>
                    </div>

                    <Form.Item style={{ marginBottom: 0, marginTop: 16 }}>
                        <Button
                            type="primary"
                            htmlType="submit"
                            loading={smsSubmitting}
                            className="wb-auth-btn-shine"
                        >
                            登录 / 注册
                        </Button>
                    </Form.Item>
                </Form>
            ) : null}

            {mode === 'email' ? (
                <Form
                    form={emailForm}
                    layout="vertical"
                    requiredMark={false}
                    onFinish={onEmailOtpFinish}
                    autoComplete="off"
                    className="wb-auth-form"
                >
                    <label className="wb-auth-label">邮箱</label>
                    <Form.Item
                        name="email"
                        rules={[
                            { required: true, message: '请输入邮箱' },
                            { type: 'email', message: '请输入有效邮箱' },
                        ]}
                    >
                        <Input
                            prefix={<MailOutlined style={ICON_MUTED} />}
                            placeholder="已注册的邮箱"
                            autoComplete="username"
                        />
                    </Form.Item>

                    <label className="wb-auth-label">验证码</label>
                    <div className="wb-auth-otp-row">
                        <Form.Item name="code" rules={[{ required: true, message: '请输入验证码' }]}>
                            <Input
                                prefix={<SafetyOutlined style={ICON_MUTED} />}
                                placeholder="邮箱验证码"
                                maxLength={8}
                                autoComplete="one-time-code"
                            />
                        </Form.Item>
                        <Button
                            className="wb-auth-btn-otp"
                            onClick={sendEmailLoginCode}
                            loading={sending}
                            disabled={countdown > 0}
                        >
                            {countdown > 0 ? `${countdown}s` : '获取验证码'}
                        </Button>
                    </div>

                    <Form.Item style={{ marginBottom: 0, marginTop: 16 }}>
                        <Button
                            type="primary"
                            htmlType="submit"
                            loading={emailSubmitting}
                            className="wb-auth-btn-shine"
                        >
                            登录
                        </Button>
                    </Form.Item>
                </Form>
            ) : null}
        </AuthLayout>
    );
};

export default LoginForm;
