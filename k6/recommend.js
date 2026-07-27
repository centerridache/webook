/**
 * 推荐接口完整压测（论文用）：K6_PROFILE=full，约 2.5 分钟
 * 答辩演示请用: k6 run recommend_demo.js  或  .\run-demo-recommend.ps1
 */
import {
  buildRecommendOptions,
  setup,
  makeRecommendDefault,
  recommendHandleSummary,
} from './lib/recommend-bench.js';

const PROFILE = __ENV.K6_PROFILE || 'full';

export const options = buildRecommendOptions(PROFILE).options;
export { setup };
export default makeRecommendDefault(PROFILE);

export function handleSummary(data) {
  return recommendHandleSummary(data, 'recommend 压测摘要', PROFILE);
}
