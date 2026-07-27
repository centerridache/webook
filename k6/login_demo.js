/**
 * 登录接口轻量压测（约 50 秒）
 */
import {
  buildLoginOptions,
  makeLoginDefault,
  loginHandleSummary,
} from './lib/login-bench.js';

const PROFILE = 'demo';

export const options = buildLoginOptions(PROFILE).options;
export default makeLoginDefault(PROFILE);

export function handleSummary(data) {
  return loginHandleSummary(data, 'login 答辩演示', PROFILE);
}
