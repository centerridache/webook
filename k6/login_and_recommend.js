/**
 * 同一次运行里分别压 login 与 recommend（两个 scenario，可独立调 VUS）。
 * recommend 在 setup 登录一次；login scenario 仍会反复打登录接口。
 */
import http from 'k6/http';
import { check, sleep } from 'k6';
import {
  baseUrl,
  jsonHeaders,
  authHeaders,
  loginCredentials,
  loginOnce,
  USER_AGENT,
} from './lib/common.js';

const loginVus = Number(__ENV.LOGIN_VUS || 20);
const recommendVus = Number(__ENV.RECOMMEND_VUS || 50);

export const options = {
  scenarios: {
    login_stress: {
      executor: 'ramping-vus',
      exec: 'loginScenario',
      startVUs: 0,
      stages: [
        { duration: '20s', target: loginVus },
        { duration: '1m', target: loginVus },
        { duration: '10s', target: 0 },
      ],
      gracefulRampDown: '5s',
    },
    recommend_stress: {
      executor: 'ramping-vus',
      exec: 'recommendScenario',
      startVUs: 0,
      stages: [
        { duration: '20s', target: recommendVus },
        { duration: '2m', target: recommendVus },
        { duration: '10s', target: 0 },
      ],
      startTime: '5s',
      gracefulRampDown: '5s',
    },
  },
  thresholds: {
    'http_req_duration{name:users_login}': ['p(95)<2000'],
    'http_req_duration{name:articles_recommend}': ['p(95)<1500'],
  },
};

export function setup() {
  const token = loginOnce();
  if (!token) {
    throw new Error('setup 登录失败');
  }
  return { token };
}

export function loginScenario() {
  const { email, password } = loginCredentials();
  const res = http.post(
    `${baseUrl()}/users/login`,
    JSON.stringify({ email, password }),
    { headers: jsonHeaders(), tags: { name: 'users_login' } },
  );
  check(res, { 'login 200': (r) => r.status === 200 });
  sleep(0.3);
}

export function recommendScenario(data) {
  const res = http.post(
    `${baseUrl()}/articles/recommend`,
    JSON.stringify({ offset: 0, limit: Number(__ENV.RECOMMEND_LIMIT || 30) }),
    {
      headers: authHeaders(data.token),
      tags: { name: 'articles_recommend' },
    },
  );
  check(res, {
    'recommend 200': (r) => r.status === 200,
    'recommend code ok': (r) => {
      try {
        const j = JSON.parse(r.body);
        return j.code === 0 || j.code === undefined;
      } catch (_) {
        return false;
      }
    },
  });
  sleep(0.5);
}
