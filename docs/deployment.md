# 部署方案

## 无镜像部署（1Panel / 服务器推荐）

不构建业务镜像：用 `golang:1.26-alpine` / `node:22-alpine` 一次性容器编译，产物（`bin/server`、`Go-Frontend-Core/dist`）通过卷挂载给 `golang` / `nginx` 运行容器。升级只需重新编译并重启容器。

完整步骤、Compose、首次迁移/管理员初始化、1Panel 反代配置见：

- [`deploy/runtime/README.md`](../deploy/runtime/README.md)
- [`deploy/runtime/docker-compose.yml`](../deploy/runtime/docker-compose.yml)

## Docker Compose 架构（本地开发）

```yaml
services:
  app:
    build: .
    ports:
      - "29090:29090"
    depends_on:
      mysql:
        condition: service_healthy
      redis:
        condition: service_healthy
    volumes:
      - ./config.yaml:/app/config.yaml
    environment:
      - GIN_MODE=release

  mysql:
    image: mysql:8
    ports:
      - "3306:3306"
    environment:
      MYSQL_ROOT_PASSWORD: ${MYSQL_ROOT_PASSWORD}
      MYSQL_DATABASE: go_backend_core
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "localhost"]
    volumes:
      - mysqldata:/var/lib/mysql

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]

volumes:
  mysqldata:
```

## 生产部署推荐

### 方案 1：Docker Compose（小规模）

- 单机部署，适合月活 < 10 万
- Nginx 反向代理 + TLS 终结
- MySQL + Redis 独立数据卷

### 方案 2：Kubernetes（大规模）

- 各模块可独立拆分为微服务后部署
- Helm Chart 管理
- Horizontal Pod Autoscaler
- Ingress Controller + Cert Manager

## 公网安全加固（后端侧）

以下配置由应用自身生效；反向代理（1Panel/OpenResty）侧的安全头、限流、上传大小与证书仍需同步配置。

### 可信反向代理（TrustedProxies）

- 配置项：`server.trusted_proxies`（IP/CIDR 列表）；环境变量 `APP_SERVER_TRUSTED_PROXIES` 使用逗号分隔，例如 `172.18.0.1/32,127.0.0.1/32`。环境变量存在但为空表示显式禁用（不信任任何转发头）。
- **默认值安全但不保留真实客户端 IP**：默认空列表，启动时调用 `SetTrustedProxies(nil)`，忽略 `X-Forwarded-For`/`X-Real-IP`，`ClientIP()` 直接取 TCP 源地址。若生产不配置而请求经反代进入，所有客户端会共享反代/网关 IP，影响按 IP 限流与审计。
- **生产建议**：
  - 只填写实际反代/网关地址（单 IP `/32` 或精确 CIDR），不要使用 `0.0.0.0/0`、`::/0` 或整个 `1panel-network` 私网段。
  - 当前生产形态（只读核查）：后端容器 `go-backend-core` 在 `1panel-network`（如 `172.18.0.16`），端口仅绑定 `127.0.0.1:29090/29092`；OpenResty 容器为 host 网络。OpenResty 经本机发布端口/桥接网关访问后端时，后端看到的源地址通常为 `1panel-network` 网关（如 `172.18.0.1`）或回环 `127.0.0.1`。上线前先用 `/api/v1/health/echo` 或抓包/日志确认实际来源，再配置例如：
    ```env
    APP_SERVER_TRUSTED_PROXIES=172.18.0.1/32
    ```
    （若实际来源为回环则填 `127.0.0.1/32`；两者都出现时同时填写。）
  - OpenResty 必须覆盖/追加由代理生成的真实 IP，不能透传客户端伪造值。推荐直接覆盖：
    ```nginx
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    ```
    若保留 `$proxy_add_x_forwarded_for`，必须确保后端 `trusted_proxies` 不包含客户端公网 IP，Gin 会从右向左取第一个非可信地址作为客户端 IP。
  - 启动日志会输出 `Gin TrustedProxies 已配置` 或 `TrustedProxies 为空...` 以及代理数量/列表（不含密钥）。

### 健康检查暴露面

- 公开保留：`/api/v1/health/ping`、`/api/v1/health/health`、`/api/v1/health/modules`（兼容容器健康检查、UAT 与 23 模块检查）。
- 收敛：`/api/v1/health/info`、`/api/v1/health/metrics` 由 `health.expose_debug` 控制，默认 `false`；默认仅允许**无转发头的本机回环直连**访问，公网/经反代请求返回 403。
- 生产如需 Prometheus/内网采集，可设置 `APP_HEALTH_EXPOSE_DEBUG=true`（仅在调试端口 `29092` 内网可达时开启），并在 OpenResty 侧拒绝公网访问 `/api/v1/health/info`、`/api/v1/health/metrics`、`/api/v1/health/echo`。详见 [`docs/modules/health/index.md`](modules/health/index.md)。

### 安全响应头

后端主引擎与调试引擎默认输出：

| 响应头 | 取值 | 说明 |
|---|---|---|
| `X-Content-Type-Options` | `nosniff` | 禁止 MIME 嗅探 |
| `X-Frame-Options` | `DENY` | 禁止被嵌入 iframe |
| `Referrer-Policy` | `no-referrer` | 不泄露来源地址 |
| `Content-Security-Policy` | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'` | 仅 API 响应；`/swagger` 与 login3rd 远程会话 HTML 跳过，避免破坏 Swagger UI/内联脚本 |
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` | 仅 TLS 直连或 `X-Forwarded-Proto: https` 时发送 |

OpenResty/Nginx 侧可统一加安全头；若与后端重复，请使用相同取值，或用 `proxy_hide_header` 隐藏后端同名头后再 `add_header`，避免同头出现不一致的多值。前端静态站点（未经过后端）的安全头与 CSP 由 OpenResty 侧负责。

### CORS

- 来源确认：当前 `Access-Control-Allow-Origin: *`、`Allow-Headers: *` 来自后端中间件 `internal/middleware/cors.go`，不是 OpenResty 配置。
- 配置项：`server.cors.allowed_origins`（环境变量 `APP_SERVER_CORS_ALLOWED_ORIGINS`，逗号分隔）、`allowed_headers`（默认 `*`）、`max_age_seconds`（默认 `86400`）。
- 默认值保持兼容：`allowed_origins: ["*"]`，允许任意来源。配置明确来源时仅回显匹配的 `Origin` 并增加 `Vary: Origin`；未匹配时不输出 `Access-Control-Allow-Origin`。
- **生产建议**：若浏览器前端与 API 同源（推荐，经同一域名反代），可配置实际前端来源，例如：
  ```env
  APP_SERVER_CORS_ALLOWED_ORIGINS=https://gc.hailong.site:8408
  ```
  多来源用逗号分隔。若还有第三方跨域调用且需要携带凭据/自定义头，请显式列出调用方来源并同步调整 `allowed_headers`；当前实现不输出 `Access-Control-Allow-Credentials`。确认无跨域需求后也可保留空值/同源策略并移除不必要来源。

## GitHub 镜像构建与服务器拉取（GHCR）

### 触发条件（按 Actions 配额控制）

流水线：`.github/workflows/ci.yml`（`Manual Release`）。

- **仅手动触发** `workflow_dispatch`：push / tag 不会自动运行，不会意外消耗 Actions 分钟。
- **仓库变量开关**：`Settings → Secrets and variables → Actions → Variables` 新增 `ENABLE_GHCR_BUILD`。
  - 值必须为 `true` 才会执行；未设置或为 `false` 时任务直接 **skipped**，不分配 runner、不消耗分钟。
  - Actions 配额不足时：保持未设置/置为 `false`，无需改动代码。
- 手动运行时可选择：
  - `image_tag`：镜像标签（`latest` / `v1.0.0`）
  - `push_latest`：是否同时更新 `latest`
  - `run_checks`：构建前是否执行 `go vet` + `go test -short`（默认关闭以节省时间）

### 产物

```
ghcr.io/allinost/go-backend-core:<image_tag>
ghcr.io/allinost/go-backend-core:latest
ghcr.io/allinost/go-backend-core:sha-<commit>
```

镜像为 `linux/amd64`，构建阶段会生成 Swagger 并编译静态二进制。

### 将 GHCR 包设为 public（推荐）

GHCR 包默认私有；公开后服务器无需登录即可拉取，也不会占用私有 Packages 配额。组织包设置入口：

`Organization settings → Packages → 选择 go-backend-core / go-frontend-core → Package settings → Danger Zone → Change visibility → Public`

或用带 `write:packages` 的 PAT 一键设置：

```bash
GH_TOKEN=ghp_xxx ./scripts/ghcr-public.sh go-backend-core go-frontend-core
```

等价 API：

```bash
curl -X PATCH \
  -H "Authorization: Bearer $GHCR_PAT" \
  -H "Accept: application/vnd.github+json" \
  https://api.github.com/orgs/Allinost/packages/container/go-backend-core \
  -d '{"visibility":"public"}'
```

前端包同理，把包名换成 `go-frontend-core`。公开前确认镜像内没有真实密码/密钥（本仓库 `config.yaml` 只保留空值或示例域名，真实值在 `.env`）。

### 服务器拉取最新镜像

```bash
cd /path/to/Go-Backend-Core
# .env 中 APP_IMAGE_TAG=latest 或指定版本
docker compose pull app
docker compose up -d --no-build app
docker image prune -f
```

只拉取不启动：

```bash
docker pull ghcr.io/allinost/go-backend-core:latest
```

> 若包仍是 private，先执行 `echo "$GHCR_PAT" | docker login ghcr.io -u <github-username> --password-stdin`（PAT 需要 `read:packages`）。

固定版本发布建议把 `.env` 的 `APP_IMAGE_TAG` 改为具体标签（如 `v1.0.0`），避免服务器无意跟随 `latest`。

### 无 Actions 配额时的替代方案

直接在服务器用仓库源码构建，不依赖 GitHub Actions：

```bash
cd /path/to/Go-Backend-Core
docker compose build --pull app
docker compose up -d app
```

> 说明：`docker-compose.yml` 同时保留 `image` 与 `build`。`pull` 使用镜像，`build` 使用本地源码，二者按命令选择。

### 前端镜像（GHCR）

前端仓库 `Go-Frontend-Core` 同样提供手动 GHCR 流水线：

```
ghcr.io/allinost/go-frontend-core:<tag>
ghcr.io/allinost/go-frontend-core:latest
ghcr.io/allinost/go-frontend-core:sha-<commit>
```

服务器拉取（包设为 public 后无需登录；仍是 private 时用 `read:packages` 的 PAT 登录）：

```bash
docker pull ghcr.io/allinost/go-frontend-core:latest
docker run -d --name go-frontend-core \
  --restart unless-stopped \
  --network 1panel-network \
  -p 8080:80 \
  ghcr.io/allinost/go-frontend-core:latest
```

- 容器内 nginx 将 `/api/` 反代到 `http://gobackendcore:29090`，需与后端同处 `1panel-network`。
- nginx 使用 Docker DNS 延迟解析后端地址：后端暂未启动时前端容器也能正常启动，后端恢复后自动可用。
- 若后端服务名不是 `gobackendcore`，需修改 `deploy/nginx.conf` 后重新构建镜像。
- 前端 API 地址也可在页面「设置 → 前端设置」中改为公网后端地址。

### 构建配置与隐私

- 仓库内 `config.yaml` 只保留空值 / 示例域名（`example.com`），真实域名、账号、密码、密钥全部放 `.env`。
- 后端 `.env` 常用项：
  - `APP_SERVER_PUBLIC_BASE_URL`：对外访问地址（回调/远程登录）
  - `CHROME_REMOTE_URL`：Browser 地址（compose 默认 `ws://chrome-browser:3000`）
  - `APP_DATABASE_*` / `APP_REDIS_*` / `APP_AUTH_JWT_SECRET` / `APP_CRYPTO_MASTER_KEY_HEX`
- 前端 `.env` 常用项：
  - `VITE_API_BASE_URL`：默认后端 API 地址
  - `VITE_APP_TITLE`：默认站点标题
  - `VITE_INTRANET_HOST` / `VITE_EASYTIER_HOST`：服务导航内网 / EasyTier 域名
  - 镜像构建时通过 Docker build args 注入；CI 从仓库 Variables 读取，未配置则使用代码兜底（`/api/v1` / `Go Admin` / 当前域名）
- `.env` 已在 `.gitignore` 中；Docker 构建上下文也已排除，不会打进镜像。
- 管理端「设置」弹窗修改的是非敏感展示配置（浏览器 localStorage / 后端 `data/settings.json`）；连接与密钥仍以 `.env` 为准。

### 应用设置持久化

- 设置文件：`data/settings.json`（0600，原子写入，可由 `APP_SETTINGS_FILE` 覆盖）
- Compose 已挂载 `./data:/app/data`，容器重建后设置保留
- 页面顶部「设置」→「前端设置」可修改 API 地址/站点标题/内网与 EasyTier 域名；「后端设置」可修改公开地址/Browser/外部工具地址；数据库、Redis、JWT 等仍需改 `.env` 后重启

### 采集浏览器（chrome-browser）

`docker-compose.yml` 内置 `chrome-browser`（browserless/chrome），供 shopchecker / login3rd 的浏览器采集使用：

- 容器内地址：`ws://chrome-browser:3000`（compose 已通过 `CHROME_REMOTE_URL` 注入）
- 宿主机调试端口：`${CHROME_HOST_PORT:-3000}:3000`
- `shm_size: 8gb`，服务器内存较小时可调低到 `2g`
- 健康检查：`/json/version`，通过后才启动 app

## 1Panel 网络与外部工具

生产环境 `gobackendcore` 与 n8n / OpenClaw / LangBot 同处 `1panel-network`，容器之间使用「容器名 + 容器端口」访问；开发环境通过 EasyTier 入口 `et.example.com` + 宿主机发布端口访问。

| 服务 | 1panel-network 内 | 开发（EasyTier） |
|---|---|---|
| gobackendcore | `http://gobackendcore:29090` | `https://et.example.com:29090` |
| n8n | `http://n8n:5678` | `https://et.example.com:5678` |
| OpenClaw | `http://openclaw:18789` | `https://et.example.com:18789` |
| LangBot | `http://langbot:5300` | `https://et.example.com:5300` |

> 开发端口以 1Panel 实际映射或反向代理为准。后端对外地址由 `.env` 的 `APP_SERVER_PUBLIC_BASE_URL` 控制（`config.yaml` 中保持为空），第三方登录回调与远程登录链接都会使用该值；若线上只发布 80/443，改这一个环境变量即可。

接入步骤、API Key 作用域、Webhook 验签、验收与排障见 [modules/integration/connectivity.md](modules/integration/connectivity.md)。

## 环境管理

| 环境 | 配置 | 数据库 |
|------|------|--------|
| local | config.local.yaml | Docker 本地 MySQL/Redis |
| dev | config.dev.yaml | 开发服务器 |
| staging | config.staging.yaml | 预发布环境 |
| production | config.prod.yaml | 生产环境 |

多环境通过 `APP_ENV` 环境变量切换，Viper 自动加载对应配置：

```bash
APP_ENV=production docker-compose up
```

## CI/CD 流水线

```yaml
# .github/workflows/ci.yml
on: [push, pull_request]
jobs:
  lint:
    - golangci-lint run
  test:
    - go test ./... -race -coverprofile=coverage.out
  build:
    - docker build -t app .
    - docker push registry/app:${GITHUB_SHA}
```

## 端口映射

| 端口 | 用途 |
|------|------|
| 29090 | 主服务 HTTP API |
| 3306 | MySQL（仅内网） |
| 5432 | PostgreSQL NAS（仅内网） |
| 6379 | Redis（仅内网） |
| 9090 | Prometheus |
| 3000 | Grafana |
