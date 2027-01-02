import React, { useEffect, useRef, useState } from 'react';
import { Button, Form, Input, App, Modal } from 'antd';
import {
    MailOutlined,
    MobileOutlined,
    LockOutlined,
    SafetyOutlined,
    UserOutlined,
} from '@ant-design/icons';
import Link from 'next/link';
import { useRouter } from 'next/router';
import axios from '@/axios/axios';
import AuthLayout from '@/components/auth-layout';

const PHONE_RE = /^1[3-9]\d{9}$/;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const ICON_MUTED = { color: 'var(--wb-muted)', fontSize: 17 };

type Mode = 'idle' | 'email' | 'phone';

function detectMode(val: string): Mode {
    const s = val.trim();
    if (PHONE_RE.test(s)) return 'phone';
    if (EMAIL_RE.test(s)) return 'email';
    return 'idle';
}

const SignupForm: React.FC = () => {
    const { message } = App.useApp();
    const [form] = Form.useForm();
    const router = useRouter();

    const [mode, setMode] = useState<Mode>('idle');
    const [countdown, setCountdown] = useState(0);
    const [sending, setSending] = useState(false);
    const [verifying, setVerifying] = useState(false);
    const [pwdModalOpen, setPwdModalOpen] = useState(false);
    const [pwdSubmitting, setPwdSubmitting] = useState(false);
    const [pwdForm] = Form.useForm();
    const countdownTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);

    useEffect(() => {
        return () => {
            if (countdownTimerRef.current) {
                clearInterval(countdownTimerRef.current);
                countdownTimerRef.current = null;
            }
        };
    }, []);

    const onAccountChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        setMode(detectMode(e.target.value));
    };

    const startCountdown = () => {
        if (countdownTimerRef.current) {
            clearInterval(countdownTimerRef.current);
            countdownTimerRef.current = null;
        }
        setCountdown(60);
        countdownTimerRef.current = setInterval(() => {
            setCountdown((prev) => {
                if (prev <= 1) {
                    if (countdownTimerRef.current) {
                        clearInterval(countdownTimerRef.current);
                        countdownTimerRef.current = null;
                    }
                    return 0;
                }
                return prev - 1;
            });
        }, 1000);
    };

    const sendCode = async () => {
        const account = form.getFieldValue('account');
        if (!account?.trim()) {
            message.warning('请先输入邮箱或手机号');
            return;
        }
        const m = detectMode(account);
        if (m === 'idle') {
            message.warning('请输入有效的邮箱或11位手机号');
            return;
        }
        setSending(true);
        try {
            const resp = await axios.post('/users/register/code/send', { account: account.trim() });
            if (resp.data.code === 0) {
                message.success(
                    m === 'email'
                        ? '验证码已发出：若已配置邮件将发到邮箱，否则请查看服务器日志'
                        : '验证码已发送，请注意查收短信',
                );
                startCountdown();
            } else if (resp.data.code === 4) {
                message.warning(resp.data.msg || '发送太频繁');
            } else {
                message.error(resp.data.msg || '发送失败');
            }
        } catch {
            message.error('网络异常');
        } finally {
            setSending(false);
        }
    };

    const verifyAndOpenPassword = async () => {
        const account = form.getFieldValue('account')?.trim();
        const code = form.getFieldValue('code');
        if (!account) {
            message.warning('请输入邮箱或手机号');
            return;
        }
        if (!code) {
            message.warning('请输入验证码');
            return;
        }
        setVerifying(true);
        try {
            const resp = await axios.post('/users/register/code/verify', { account, code });
            if (resp.data.code === 0) {
                message.success(resp.data.msg || '验证成功');
                pwdForm.setFieldsValue({ password: '', confirmPassword: '' });
                setPwdModalOpen(true);
            } else if (resp.data.code === 4) {
                message.warning(resp.data.msg || '验证码有误');
            } else {
                message.error(resp.data.msg || '验证失败');
            }
        } catch {
            message.error('网络异常');
        } finally {
            setVerifying(false);
        }
    };

    const submitPassword = async () => {
        const account = form.getFieldValue('account')?.trim();
        try {
            const { password, confirmPassword } = await pwdForm.validateFields();
            if (password !== confirmPassword) {
                message.error('两次密码不一致');
                return;
            }
            setPwdSubmitting(true);
            const resp = await axios.post('/users/register/complete', {
                account,
                password,
                confirmPassword,
            });
            if (resp.data.code === 0) {
                message.success('注册成功');
                setPwdModalOpen(false);
                router.push('/');
            } else if (resp.data.code === 4) {
                message.warning(resp.data.msg || '注册失败');
            } else {
                message.error(resp.data.msg || '系统错误');
            }
        } catch {
            /* validateFields failed */
        } finally {
            setPwdSubmitting(false);
        }
    };

    const modeHint =
        mode === 'email'
            ? '将按邮箱注册，验证码见邮件或后端日志'
            : mode === 'phone'
              ? '将按手机号注册，短信收取验证码'
              : '支持邮箱或 11 位手机号';

    const accountPrefix =
        mode === 'phone' ? (
            <MobileOutlined style={ICON_MUTED} />
        ) : mode === 'email' ? (
            <MailOutlined style={ICON_MUTED} />
        ) : (
            <UserOutlined style={ICON_MUTED} />
        );

    return (
        <AuthLayout
            variant="signup"
            title="创建账号"
            subtitle="验证身份后设置密码，即可开始创作"
            footer={
                <p className="wb-auth-glass__foot">
                    已有账号？<Link href="/users/login">去登录</Link>
                </p>
            }
        >
            <Form form={form} autoComplete="off" layout="vertical" className="wb-auth-form">
                <label className="wb-auth-label">邮箱或手机号</label>
                <Form.Item
                    name="account"
                    rules={[
                        { required: true, message: '请输入邮箱或手机号' },
                        {
                            validator: (_, v) => {
                                if (!v) return Promise.resolve();
                                if (PHONE_RE.test(v.trim()) || EMAIL_RE.test(v.trim())) {
                                    return Promise.resolve();
                                }
                                return Promise.reject('请输入有效邮箱或11位手机号');
                            },
                        },
                    ]}
                >
                    <Input
                        prefix={accountPrefix}
                        placeholder="your@email.com 或 13800000000"
                        onChange={onAccountChange}
                        maxLength={64}
                    />
                </Form.Item>

                <p className="wb-auth-hint">{modeHint}</p>

                <label className="wb-auth-label">验证码</label>
                <div className="wb-auth-otp-row">
                    <Form.Item name="code" rules={[{ required: true, message: '请输入验证码' }]}>
                        <Input
                            prefix={<SafetyOutlined style={ICON_MUTED} />}
                            placeholder="6 位验证码"
                            maxLength={8}
                        />
                    </Form.Item>
                    <Button
                        className="wb-auth-btn-otp"
                        onClick={sendCode}
                        loading={sending}
                        disabled={countdown > 0}
                    >
                        {countdown > 0 ? `${countdown}s` : '获取验证码'}
                    </Button>
                </div>

                <Form.Item style={{ marginBottom: 0, marginTop: 18 }}>
                    <Button
                        type="primary"
                        block
                        size="large"
                        loading={verifying}
                        className="wb-auth-btn-shine wb-auth-btn-shine--signup"
                        onClick={verifyAndOpenPassword}
                    >
                        验证并设置密码
                    </Button>
                </Form.Item>
            </Form>

            <Modal
                title="设置登录密码"
                open={pwdModalOpen}
                onCancel={() => setPwdModalOpen(false)}
                footer={null}
                destroyOnClose
                wrapClassName="wb-auth-modal"
            >
                <Form form={pwdForm} layout="vertical" className="wb-auth-form" onFinish={submitPassword}>
                    <Form.Item
                        name="password"
                        label={<span className="wb-auth-label">密码</span>}
                        rules={[
                            { required: true, message: '请输入密码' },
                            { min: 8, message: '至少8位' },
                            {
                                pattern: /^(?=.*[A-Za-z])(?=.*\d)(?=.*[$@$!%*#?&])/,
                                message: '需包含字母、数字和特殊字符',
                            },
                        ]}
                    >
                        <Input.Password prefix={<LockOutlined style={ICON_MUTED} />} placeholder="至少 8 位" />
                    </Form.Item>
                    <Form.Item
                        name="confirmPassword"
                        label={<span className="wb-auth-label">确认密码</span>}
                        dependencies={['password']}
                        rules={[
                            { required: true, message: '请确认密码' },
                            ({ getFieldValue }) => ({
                                validator(_, v) {
                                    if (!v || getFieldValue('password') === v) {
                                        return Promise.resolve();
                                    }
                                    return Promise.reject('两次密码不一致');
                                },
                            }),
                        ]}
                    >
                        <Input.Password prefix={<LockOutlined style={ICON_MUTED} />} placeholder="再次输入密码" />
                    </Form.Item>
                    <Form.Item style={{ marginBottom: 0 }}>
                        <Button
                            type="primary"
                            htmlType="submit"
                            block
                            loading={pwdSubmitting}
                            className="wb-auth-btn-shine wb-auth-btn-shine--signup"
                        >
                            完成注册
                        </Button>
                    </Form.Item>
                </Form>
            </Modal>
        </AuthLayout>
    );
};

export default SignupForm;
