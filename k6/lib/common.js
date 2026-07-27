import http from 'k6/http';
import { check } from 'k6';
import { baseUrl, loginCredentials } from './config.js';

export { baseUrl, loginCredentials };

/** 与压测脚本、后端 JWT UserAgent 校验保持一致 */
export const USER_AGENT = __ENV.USER_AGENT || 'webook-k6-loadtest/1.0';

export function jsonHeaders(extra = {}) {
  return {
    'Content-Type': 'application/json',
    'User-Agent': USER_AGENT,
    ...extra,
  };
}

export function authHeaders(token, extra = {}) {
  return jsonHeaders({
    Authorization: `Bearer ${token}`,
    ...extra,
  });
}

/**
 * POST /users/login，成功时 token 在响应头 x-jwt-token。
 */
export function loginOnce() {
  const { email, password } = loginCredentials();
  const res = http.post(
    `${baseUrl()}/users/login`,
    JSON.stringify({ email, password }),
    { headers: jsonHeaders(), tags: { name: 'users_login' } },
  );
  const ok = check(res, {
    'login status 200': (r) => r.status === 200,
    'login has jwt': (r) => !!(r.headers['X-Jwt-Token'] || r.headers['x-jwt-token']),
  });
  if (!ok) {
    console.error(`login failed: status=${res.status} body=${res.body}`);
    return null;
  }
  return res.headers['X-Jwt-Token'] || res.headers['x-jwt-token'];
}
