/**
 * 压测档位：demo（答辩演示，约 50s）/ full（论文完整压测）
 * 环境变量 K6_PROFILE 可覆盖；各脚本也可写死 profile 参数。
 */
export const PROFILES = {
  demo: {
    vus: 10,
    rampUp: '10s',
    hold: '30s',
    rampDown: '10s',
    sleep: 0.5,
    p95Ms: 3000,
  },
  full: {
    vus: 50,
    rampUp: '30s',
    hold: '2m',
    rampDown: '15s',
    sleep: 0.5,
    p95Ms: 3000,
  },
};

/** login 专用 full 档位（并发略低） */
export const LOGIN_PROFILES = {
  demo: { ...PROFILES.demo, vus: 10, hold: '30s', sleep: 0.3 },
  full: { ...PROFILES.full, vus: 30, hold: '1m', sleep: 0.3 },
};

export function getProfile(kind = 'recommend', forced) {
  const key = (forced || __ENV.K6_PROFILE || 'full').toLowerCase();
  const table = kind === 'login' ? LOGIN_PROFILES : PROFILES;
  return table[key] || table.full;
}

/** 阶梯加压 stages；VUS/RAMP_* 环境变量仍可覆盖 profile */
export function rampingStages(profile, defaultVus) {
  const target = Number(__ENV.VUS || defaultVus || profile.vus);
  return [
    { duration: __ENV.RAMP_UP || profile.rampUp, target },
    { duration: __ENV.HOLD || profile.hold, target },
    { duration: __ENV.RAMP_DOWN || profile.rampDown, target: 0 },
  ];
}
