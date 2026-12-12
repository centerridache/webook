import http from 'k6/http';
import { check, sleep } from 'k6';
import { baseUrl, authHeaders, loginOnce, USER_AGENT } from './common.js';
import { buildStdoutSummary } from './summary.js';
import { getProfile, rampingStages } from './scenarios.js';

export function buildRecommendOptions(profileKey) {
  const profile = getProfile('recommend', profileKey);
  const p95Ms = Number(__ENV.P95_MS || profile.p95Ms);
  return {
    options: {
      scenarios: {
        recommend: {
          executor: 'ramping-vus',
          startVUs: 0,
          stages: rampingStages(profile, profile.vus),
          gracefulRampDown: '10s',
        },
      },
      thresholds: {
        'checks{check:business_ok}': ['rate>0.98'],
      http_req_failed: ['rate<0.02'],
        'http_req_duration{name:articles_recommend}': [`p(95)<${p95Ms}`],
      },
    },
    profile,
    p95Ms,
  };
}

export function setup() {
  const token = loginOnce();
  if (!token) {
    throw new Error('setup 登录失败，请检查 BASE_URL / TEST_EMAIL / TEST_PASSWORD');
  }
  return { token };
}

export function makeRecommendDefault(profileKey) {
  return function recommendDefault(data) {
    const limit = Number(__ENV.RECOMMEND_LIMIT || 30);
    const res = http.post(
      `${baseUrl()}/articles/recommend`,
      JSON.stringify({ offset: 0, limit }),
      {
        headers: authHeaders(data.token),
        tags: { name: 'articles_recommend' },
      },
    );

    check(res, {
      'status is 200': (r) => r.status === 200,
      'business_ok': (r) => {
        try {
          const j = JSON.parse(r.body);
          return j.code === 0 && Array.isArray(j.data);
        } catch (_) {
          return false;
        }
      },
    });

    const profile = getProfile('recommend', profileKey);
    sleep(Number(__ENV.SLEEP || profile.sleep));
  };
}

export function recommendHandleSummary(data, title, profileKey) {
  const { p95Ms } = buildRecommendOptions(profileKey);
  return {
    stdout: buildStdoutSummary(title, data, [
      `BASE_URL=${baseUrl()}  USER_AGENT=${USER_AGENT}`,
      `K6_PROFILE=${profileKey || __ENV.K6_PROFILE || 'full'}`,
      `threshold p95 < ${p95Ms}ms`,
    ]),
  };
}
