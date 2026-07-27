/**
 * 推荐接口轻量压测（约 50 秒）
 * 前置：webook :8080 + Redis/MySQL + interactive/follow gRPC
 * 配置：复制 config/local.example.json → config/local.json 填写测试账号
 * 运行：k6 run recommend_demo.js
 */
import {
  buildRecommendOptions,
  setup,
  makeRecommendDefault,
  recommendHandleSummary,
} from './lib/recommend-bench.js';

const PROFILE = 'demo';

export const options = buildRecommendOptions(PROFILE).options;
export { setup };
export default makeRecommendDefault(PROFILE);

export function handleSummary(data) {
  return recommendHandleSummary(data, 'recommend 答辩演示', PROFILE);
}
