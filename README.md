# WeBook

轻量内容社区：阅读推荐、富文本创作、AI 内容审核、站外 AI 新闻速递。

## 开源 / 部署前请修改

克隆或上云前，按自己的环境改这些地方（仓库里是示例值）：

| 文件 | 改什么 |
|------|--------|
| `webook/config/dev.yaml` → `web.cors_allow_origins` | 改成你的前端 Origin（本地 `http://localhost:3100` 已有；云上写 `http://你的公网IP` 和 `http://你的公网IP:*`） |
| `webook/config/dev.yaml` → `db` / `redis` / `kafka` | 若中间件不在本机默认端口，改 DSN 与地址 |
| `webook/config/dev.yaml` → `aliyun.dm.account_name` | 不用阿里云邮件可忽略；要用就改成你的发信地址 |
| `webook/config/dev.yaml` → `content_review` | 无 DeepSeek Key 时改为 `provider: local`；用 AI 审核则设置环境变量 `DEEPSEEK_API_KEY` |
| 环境变量 `WEBOOK_JWT_AT_KEY` / `WEBOOK_JWT_RT_KEY` | **上云必配**：分别设置高强度随机字符串作为 Access / Refresh JWT 签名密钥 |
| `webook-fe/.env.production` | 从 `.env.production.example` 复制，把 `NEXT_PUBLIC_API_BASE` 改成你的后端地址（如 `http://公网IP:8080`） |
| GitHub 仓库设置 | 选好开源协议（MIT / Apache-2.0 等），需要时可把仓库设为「公开」 |

本地只跑通：一般只改 CORS（已含 localhost）+ 起 Docker + 起后端前端即可。

---

技术栈概览：

| 部分 | 技术 |
|------|------|
| 后端 | Go + Gin + Wire，MySQL / Redis / Kafka / etcd / Elasticsearch |
| 前端 | Next.js 13 + Ant Design Pro + TypeScript |
| 基础设施 | Docker Compose |

仓库目录：

```text
.
├── webook/          # 后端（主服务 + 若干微服务）
├── webook-fe/       # 前端
├── k6/              # 压测脚本（可选）
└── README.md
```

---

## 环境要求

- Go **1.22+**（本仓库 `go.mod` 标注更高版本时以之为准）
- Node.js **18+** / npm
- Docker + Docker Compose
- Git

---

## 一、启动依赖（Docker）

在 `webook` 目录启动中间件：

```bash
cd webook
docker compose up -d
```

常用端口：

| 服务 | 端口 |
|------|------|
| MySQL | `13316` → 容器内 3306 |
| Redis | `6379` |
| etcd | `12379` → 容器内 2379 |
| Kafka（宿主机） | `9094` |
| Elasticsearch | `9200` |
| Prometheus | `9090` |
| Zipkin | `9411` |
| Grafana | `13001` |

首次启动 MySQL 会执行 `webook/script/mysql/init.sql` 建库。  
**不要**随便执行 `docker compose down -v`，会删掉数据卷。

配置见 `webook/config/dev.yaml`（DSN、Redis、Kafka、CORS 等）。

---

## 二、启动后端

模块路径：`github.com/webook-project/webook`，请在**仓库根目录**执行 Go 命令。

### 1. 安装依赖

```bash
# 仓库根目录
go mod tidy
```

### 2. 启动微服务（按需）

主站会通过 etcd / gRPC 调用互动、关注、评论、搜索等服务。本地完整体验建议至少启动：

```bash
# 互动服务
go run ./webook/interactive --config=webook/config/dev.yaml

# 关注服务
go run ./webook/follow --config=webook/config/dev.yaml

# 评论服务（如有）
go run ./webook/comment --config=webook/config/dev.yaml

# 搜索服务（如有）
go run ./webook/search --config=webook/config/dev.yaml

# 动态流服务（关注流 & 互动动态）
go run ./webook/feed --config=webook/feed/config/dev.yaml
```

> 各子服务若使用自己的 `config/config.yaml`，以该服务目录下配置为准；可用 `--config` 指定路径。

### 3. 启动主服务

```bash
# 仓库根目录
go run ./webook --config=webook/config/dev.yaml
```

- HTTP API：`http://localhost:8080`
- Prometheus metrics：`http://localhost:8081/metrics`
- 健康检查：`GET http://localhost:8080/hello` → `hello world`

### 可选：AI 内容审核

`webook/config/dev.yaml` 中 `content_review`：

- `provider: local`：仅本地敏感词
- `provider: deepseek`：需设置环境变量 `DEEPSEEK_API_KEY`

短信 / 邮件验证码依赖阿里云等配置；未配置时验证码多打在服务端日志。

---

## 三、启动前端

```bash
cd webook-fe
npm install
npm run dev
```

浏览器打开：**http://localhost:3100**

> Windows 上若 3000 端口被 Hyper-V 占用，本项目开发端口固定为 **3100**。

本地默认请求 `http://localhost:8080`。生产 / 云上构建请配置 API 地址：

```bash
# 复制示例后修改
cp .env.production.example .env.production
# NEXT_PUBLIC_API_BASE=http://你的后端地址:8080

npm run build
npm run start   # 或用 pm2：pm2 start npm --name webook-fe -- start -- -p 3100
```

---

## 四、本地联调检查清单

1. `docker compose ps` 依赖均为 Up  
2. 主服务 `:8080`、前端 `:3100` 可访问  
3. 注册 / 登录 → 首页推荐 → 写文章 → 发表  
4. 跨域：前端 Origin 须出现在 `web.cors_allow_origins`（本地已含 `http://localhost:3100`）

云上部署时，若前端在 `http://公网IP`（80 端口），后端 CORS 需包含：

```yaml
web:
  cors_allow_origins:
    - "http://你的公网IP"
    - "http://你的公网IP:*"
```

改完配置后**重启后端**。

---

## 五、压测（可选）

```bash
cd k6
# 详见 k6/README.md
```

---

## 六、常见问题

| 现象 | 处理 |
|------|------|
| 接口 403，浏览器 OPTIONS 失败 | CORS 未放行当前 Origin，改 `dev.yaml` 后重启后端 |
| 接口 401 | 未登录或 Token 失效，重新登录 |
| 前端 API 404 | 检查 `NEXT_PUBLIC_API_BASE`；直连后端须带 `:8080` |
| MySQL 连不上 | 确认 Compose 已起，DSN 端口为 `13316` |
| Kafka 连不上 | 宿主机用 `127.0.0.1:9094`，避免 `localhost` 解析到 IPv6 |

---

## License

本项目采用 [MIT License](./LICENSE) 开源许可协议。
