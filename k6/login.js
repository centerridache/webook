/**
 * 登录接口完整压测：K6_PROFILE=full
 * 命令: k6 run login_demo.js  或  .\run-demo-login.ps1
 */
import {
  buildLoginOptions,
  makeLoginDefault,
  loginHandleSummary,
} from './lib/login-bench.js';

const PROFILE = __ENV.K6_PROFILE || 'full';

export const options = buildLoginOptions(PROFILE).options;
export default makeLoginDefault(PROFILE);

export function handleSummary(data) {
  return loginHandleSummary(data, 'login 压测摘要', PROFILE);
}
