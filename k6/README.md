# Webook k6 压测（login / recommend）

## 前置

1. 安装 [k6](https://k6.io/docs/get-started/installation/)。
2. **一次性配置**：复制 `config/local.example.json` → `config/local.json`，填写测试账号（勿用生产管理员）。
3. 目标服务已启动：`webook`（`:8080`），**Redis、MySQL、interactive / follow gRPC** 正常。
4. 指标（可选）：`http://localhost:8081/metrics`、Grafana。

## 答辩演示（推荐，约 50 秒）

```powershell
cd k6
Copy-Item config\local.example.json config\local.json
# 编辑 config\local.json 填写 testEmail、testPassword

.\run-demo-recommend.ps1
```

或直接：

```powershell
k6 run recommend_demo.js
```

| 脚本 | 说明 |
|------|------|
| `recommend_demo.js` | 推荐接口，10 VU，爬升 10s + 保持 30s |
| `login_demo.js` | 登录接口，同上轻量档位 |
| `run-demo-recommend.ps1` | 检查 `local.json` 后跑 recommend 演示 |
| `run-demo-login.ps1` | 登录演示 |

## 论文完整压测（约 2.5 分钟）

```powershell
.\run-full-recommend.ps1
# 或
k6 run recommend.js
```

## 配置优先级

1. 环境变量（覆盖文件）
2. `config/local.json`（本地默认，已 gitignore）

| 变量 / 字段 | 说明 | 默认 |
|-------------|------|------|
| `baseUrl` / `BASE_URL` | API 根地址 | `http://localhost:8080` |
| `testEmail` / `TEST_EMAIL` | 登录邮箱 | **必填** |
| `testPassword` / `TEST_PASSWORD` | 登录密码 | **必填** |
| `K6_PROFILE` | `demo` / `full` | 见各脚本 |
| `USER_AGENT` | 须与登录一致 | `webook-k6-loadtest/1.0` |
| `VUS` / `RAMP_UP` / `HOLD` / `RAMP_DOWN` | 覆盖档位 | 见 `lib/scenarios.js` |
| `RECOMMEND_LIMIT` | 推荐条数 | `30` |
| `P95_MS` | recommend p95 阈值（ms） | `3000` |

档位定义见 `lib/scenarios.js`：

- **demo**：10 VU，10s + 30s + 10s（答辩用）
- **full**：50 VU，30s + 2m + 15s（论文用）

## 其他脚本

```powershell
k6 run login.js
k6 run login_and_recommend.js
```

`login_and_recommend.js` 仍用环境变量，未接 `local.json`（需自行 `export` 账号）。

## 结果怎么看

- 终端末尾：RPS、失败率、p95。
- 大量 **401**：检查 `USER_AGENT` 是否与登录一致。
- **setup 登录失败**：webook 未起、账号错、未配置 `local.json`。

## 注意

- **不要**高并发压短信、发文章等写接口。
- `login` 压测会在 Redis 写入 session，测完可清测试 key。
- `recommend` 为全链路（MySQL + Redis + gRPC）。
