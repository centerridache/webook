import http from 'k6/http';
import { check, sleep } from 'k6';
import { baseUrl, jsonHeaders, loginCredentials, USER_AGENT } from './common.js';
import { buildStdoutSummary } from './summary.js';
import { getProfile, rampingStages } from './scenarios.js';

export function buildLoginOptions(profileKey) {
  const profile = getProfile('login', profileKey);
  return {
    options: {
      scenarios: {
        login: {
          executor: 'ramping-vus',
          startVUs: 0,
          stages: rampingStages(profile, profile.vus),
          gracefulRampDown: '10s',
        },
      },
      thresholds: {
        http_req_failed: ['rate<0.05'],
        'http_req_duration{name:users_login}': ['p(95)<2000'],
      },
    },
    profile,
  };
}

export function makeLoginDefault(profileKey) {
  return function loginDefault() {
    const { email, password } = loginCredentials();
    const res = http.post(
      `${baseUrl()}/users/login`,
      JSON.stringify({ email, password }),
      {
        headers: jsonHeaders(),
        tags: { name: 'users_login' },
      },
    );

    check(res, {
      'status is 200': (r) => r.status === 200,
      'body ok or jwt present': (r) =>
        (r.body && String(r.body).includes('登录成功')) ||
        !!(r.headers['X-Jwt-Token'] || r.headers['x-jwt-token']),
    });

    const profile = getProfile('login', profileKey);
    sleep(Number(__ENV.SLEEP || profile.sleep));
  };
}

export function loginHandleSummary(data, title, profileKey) {
  return {
    stdout: buildStdoutSummary(title, data, [
      `BASE_URL=${baseUrl()}  USER_AGENT=${USER_AGENT}`,
      `K6_PROFILE=${profileKey || __ENV.K6_PROFILE || 'full'}`,
    ]),
  };
}
