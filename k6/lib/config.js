/**
 * 本地压测配置：优先环境变量，其次 config/local.json（勿提交仓库）
 * 复制 config/local.example.json → config/local.json 并填写测试账号。
 */
function loadLocalFile() {
  const paths = ['../config/local.json', '../config/local.example.json'];
  for (const p of paths) {
    try {
      const data = JSON.parse(open(p));
      if (p.includes('example')) {
        console.warn(
          `[k6] 使用 ${p}；建议复制为 config/local.json，勿把真实密码提交到 Git`,
        );
      }
      return data;
    } catch (_) {
      // 尝试下一个路径
    }
  }
  return {};
}

const local = loadLocalFile();

export function baseUrl() {
  const u = (__ENV.BASE_URL || local.baseUrl || 'http://localhost:8080').replace(
    /\/+$/,
    '',
  );
  return u;
}

export function loginCredentials() {
  const email = __ENV.TEST_EMAIL || local.testEmail;
  const password = __ENV.TEST_PASSWORD || local.testPassword;
  if (!email || !password) {
    throw new Error(
      '未读到测试账号：请设置环境变量 TEST_EMAIL/TEST_PASSWORD，' +
        '或在 k6/config/local.json 中填写 testEmail、testPassword（勿只改 local.example.json 却不复制为 local.json）',
    );
  }
  return { email, password };
}
