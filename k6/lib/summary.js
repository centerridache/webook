/** k6 handleSummary 安全格式化（部分分位在部分版本里可能不存在） */
function fmtNum(v, digits = 2) {
  if (v == null || Number.isNaN(v)) return 'n/a';
  return Number(v).toFixed(digits);
}

/** duration 指标 values：k6 为秒，转成 ms 展示 */
export function formatHttpDuration(values) {
  if (!values) return 'latency: n/a';
  const toMs = (v) => (v == null ? 'n/a' : fmtNum(v * 1000, 0));
  return [
    `latency avg=${toMs(values.avg)}ms`,
    `med=${toMs(values.med)}ms`,
    `p90=${toMs(values['p(90)'])}ms`,
    `p95=${toMs(values['p(95)'])}ms`,
    `max=${toMs(values.max)}ms`,
  ].join(' ');
}

export function buildStdoutSummary(title, data, extraLines = []) {
  const m = data.metrics;
  const dur =
    (m['http_req_duration{name:articles_recommend}'] &&
      m['http_req_duration{name:articles_recommend}'].values) ||
    (m['http_req_duration{name:users_login}'] &&
      m['http_req_duration{name:users_login}'].values) ||
    (m.http_req_duration && m.http_req_duration.values);
  const rps = m.http_reqs && m.http_reqs.values.rate;
  const fail = m.http_req_failed && m.http_req_failed.values.rate;
  const lines = [
    `\n=== ${title} ===`,
    ...extraLines,
    `http_reqs/s: ${fmtNum(rps)}`,
    `failed rate: ${fail != null ? fmtNum(fail * 100) + '%' : 'n/a'}`,
    formatHttpDuration(dur),
    '',
  ];
  return lines.join('\n');
}
