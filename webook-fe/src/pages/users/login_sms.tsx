import { useEffect } from 'react';
import { useRouter } from 'next/router';

/** 兼容旧链接：统一到主登录页「手机登录」分段 */
const LoginSmsRedirect: React.FC = () => {
    const router = useRouter();
    useEffect(() => {
        router.replace('/users/login?mode=phone');
    }, [router]);
    return null;
};

export default LoginSmsRedirect;
