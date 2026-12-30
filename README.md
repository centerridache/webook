# WeBook — 分布式微服务内容创作与推荐社区

[![CI](https://github.com/centerridache/webook/actions/workflows/ci.yml/badge.svg)](https://github.com/centerridache/webook/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go)](./go.mod)
[![Next.js](https://img.shields.io/badge/Next.js-13.4-000000?logo=next.js)](./webook-fe/package.json)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

**WeBook** 是一个基于 **Go 微服务架构 + Next.js 13** 构建的生产级技术/内容社区系统，涵盖多路并发推荐召回、推拉结合（Push/Pull）动态流、富文本创作与标签专栏、创作者公开主页、本地规则 + DeepSeek AI 双层内容安全审核、微信扫码打赏以及全链路 OpenTelemetry 可观测性体系。

---

## 核心工程架构亮点

1. **读写分离与多路并发推荐（`webook/internal/web` & `service`）**
   - **制作库 / 线上库隔离**：创作者草稿库（`articles`）与读者线上库（`published_articles`）物理分离，结合 Redis 首页与详情多级缓存，兼顾频繁编辑与高并发阅读。
   - **三路并发召回**：`/articles/recommend` 基于 `errgroup` 并发拉取本地/Redis 热榜 TopN、最新探索池与关注关系加权池，各支路均埋设独立 OpenTelemetry 子 Span。
2. **推拉结合（Push / Pull）Feed 动态流（`webook/feed`）**
   - 发文、点赞、关注事件经 **Kafka** 异步解耦投递至 `feed` 微服务；普通创作者走**写扩散（收件箱 Push）**降低读取延迟，大 V 走**读扩散（发件箱 Pull）**规避粉丝风暴，由网关 `/feed/list` 聚合游标分页输出。
3. **创作者公开主页与标签专栏体系（`webook/tag` & `/authors/*`）**
   - 独立 `tag` gRPC 微服务支持用户标签预热、多级缓存、文章标签覆盖绑定（带网关侧 IDOR 归属权校验）及按标签筛选创作者公开作品集。
4. **双层 AI 内容安全审核与纵深防御**
   - **内容审核**：内联大图自动剥离减负 → 本地敏感词及高危组合词秒级预判 → **DeepSeek** 结构化 JSON 语义复核，审核轨迹异步复用受监控的主库连接池落库。
   - **Web 与认证安全**：前后端双端 HTML 白名单清洗防存储型 XSS；JWT 支持环境变量注入、`User-Agent` 绑定与 **一次性 `RefreshToken` (`ssid`) 轮换**；基于 **Redis + Lua** 的全局 / 验证码 / 发文分级滑动窗口限流。
5. **全链路可观测性与不停机数据迁移底座**
   - **Tracing + Logging + Metrics**：全网关与核心 gRPC 微服务统一接入 **OpenTelemetry + Zipkin**（W3C `TraceContext` 跨 HTTP → gRPC `metadata` → GORM SQL 透传），`logger.WithCtx` 自动将 `trace_id` / `span_id` 注入 **Uber Zap** 结构化日志；`:8081/metrics` 暴露 HTTP、GORM 分位数与业务错误码 Prometheus 指标。
   - **双写在线迁移器（`webook/pkg/migrator`）**：内置源库/目标库双写连接池、全量+增量校验器与 Kafka 自动修复消费者，支持零停机分库分表迁移。

---

## 微服务与编译单元全景

仓库共包含 **10 个可独立编译的 Go 服务单元**（均由 GitHub Actions CI 每次提交自动执行 `go vet`、全量编译与核心单测校验）：

| 编译路径 | 服务名 | 默认端口 | 核心职责 |
| :--- | :--- | :--- | :--- |
| `./webook` | `webook` (Gateway) | `:8080` / `:8081` | HTTP BFF 网关、JWT 鉴权、分级限流、AI 审核、多路召回与定时任务 |
| `./webook/interactive` | `interactive` | `:8090` | 阅读 / 点赞 / 收藏计数、双缓存与 Kafka 批量消费落库 |
| `./webook/follow` | `follow` | `:8095` (etcd) | 关注 / 取关关系图谱、粉丝与关注统计 |
| `./webook/tag` | `tag` | `:8097` | 创作者标签管理、资源标签绑定与启动缓存预热 |
| `./webook/comment` | `comment` | `:8098` | 无限层级嵌套评论树、游标分页与热点回复聚合 |
| `./webook/feed` | `feed` | `:8096` (etcd) | 推拉结合收发件箱动态流与 Kafka 事件消费 |
| `./webook/search` | `search` | `:8099` | 基于 Elasticsearch 8 的用户与文章全文检索及实时同步 |
| `./webook/reward` | `reward` | `:8100` | 文章赞赏单生命周期管理与入账编排 |
| `./webook/payment` | `payment` | `:8101` | 微信支付 Native 扫码下单、回调验签与定时对账 |
| `./webook/account` | `account` | `:8082` | 创作者收益账户与平台分成记账 |

---

## 快速启动指南

### 1. 启动基础设施（Docker Compose）

```bash
cd webook
docker compose up -d
```

常用基础组件端口：MySQL (`13316`)、Redis (`6379`)、etcd (`12379`)、Kafka (`127.0.0.1:9094`)、Elasticsearch (`9200`)、Prometheus (`9090`)、Zipkin (`9411`)、Grafana (`13001`)。首次启动会自动执行 `webook/script/mysql/init.sql` 初始化各微服务数据库。

### 2. 启动后端网关与微服务

在**仓库根目录**（含 `go.mod`）可按需启动各微服务与主网关，或在 Linux 服务器直接使用一键编排脚本 `bash webook/start-all.sh start`：

```bash
# 核心微服务
go run ./webook/interactive --config=webook/interactive/config/dev.yaml
go run ./webook/follow      --config=webook/follow/config.yaml
go run ./webook/feed        --config=webook/feed/config/dev.yaml
go run ./webook/tag         --config=webook/tag/config/dev.yaml
go run ./webook/comment     --config=webook/comment/config/dev.yaml
go run ./webook/search      --config=webook/search/config/dev.yaml

# 主 HTTP 网关 (:8080)
go run ./webook --config=webook/config/dev.yaml
```

> **生产部署提示**：上云前请通过环境变量 `WEBOOK_JWT_AT_KEY`、`WEBOOK_JWT_RT_KEY` 注入随机高强度密钥；启用 DeepSeek 审核时配置 `DEEPSEEK_API_KEY`（无 Key 时可将 `webook/config/dev.yaml` 中 `content_review.provider` 设为 `local`）；并在 `web.cors_allow_origins` 填入前端实际访问域名或公网 IP。

### 3. 启动 Next.js 前端

```bash
cd webook-fe
npm install
npm run dev
```

浏览器访问 **http://localhost:3100**（Windows 下避开 Hyper-V 常见占用的 3000 端口）。生产构建复制 `.env.production.example` 为 `.env.production` 并配置 `NEXT_PUBLIC_API_BASE` 后执行 `npm run build && npm run start`。

---

## 质量保障与压测

- **自动化流水线**：[`.github/workflows/ci.yml`](./.github/workflows/ci.yml) 对每次 Push / PR 自动执行 `go vet ./webook/...`、全部 10 个微服务二进制构建、`web / service / repository / logger` 单元测试以及前端 `Next.js Typecheck & Production Build`。
- **高并发压测**：`k6/` 目录提供登录与推荐流压测脚本（详见 [`k6/README.md`](./k6/README.md)）。

## License

本项目采用 [MIT License](./LICENSE) 开源许可协议。
