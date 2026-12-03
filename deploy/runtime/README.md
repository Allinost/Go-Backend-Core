# 无镜像部署：Go-Backend-Core + Go-Frontend-Core

这套编排**不构建业务镜像**，只把官方 `golang` / `node` 容器当“编译器”，把产物和配置通过卷挂载给运行容器。升级时重新编译、重启容器即可，不会产生 `ghcr.io/allinost/*` 镜像。

```
┌────────────────────── 一次性构建容器 ──────────────────────┐
│ golang:1.26-alpine  →  Go-Backend-Core/bin/server        │
│ node:22-alpine      →  Go-Frontend-Core/dist             │
└───────────────────────────────────────────────────────────┘
             │ 绑定挂载产物                    │ 绑定挂载 dist
             ▼                                ▼
   golang:1.26-alpine (backend)      nginx:1.27-alpine (frontend，方式 A)
   挂载 bin/config/migrations/data   或 1Panel OpenResty 直接托管 dist（方式 B）
             │                                │
             └──────── 1panel-network ────────┘
                  gobackendcore:29090  ←  pgsql / redis / n8n ...
```

| 文件 | 用途 |
|---|---|
| `docker-compose.yml` | 后端运行、前端运行（profile `frontend-nginx`）、可选 chrome |
| `docker-compose.release.yml` | 直接使用 `release/` 预编译产物的后端编排 |
| `.env.example` | Compose 的 PG/Redis/域名/端口参数 |
| `scripts/build-backend.sh` | 编译 `bin/server`、`bin/v3admin` |
| `scripts/build-frontend.sh` | 构建 `dist/`（自动处理 NKUI） |
| `upgrade.sh` | 方式 A：前后端全量升级 |
| `upgrade-openresty.sh` | 方式 B：前后端全量升级 + 同步到 1Panel 站点目录 |
| `sync-frontend-openresty.sh` | 方式 B：只升级前端 |
| `openresty/app.example.com.locations.conf` | 1Panel OpenResty 的 location 参考片段 |

## 1. 目录约定

三个仓库放在同一个父目录，`Go-Frontend-Core` 的 `package.json` 依赖 `file:../NKUI/Vue3`，所以 **NKUI 必须与前端仓库同级**：

```
/opt/allinost/
├── Go-Backend-Core/
│   ├── bin/server              # 构建产物
│   ├── bin/v3admin             # 管理员初始化工具
│   ├── config.yaml
│   ├── migrations/
│   ├── data/                   # settings.json
│   ├── logs/
│   ├── .env                    # 应用密钥
│   └── deploy/runtime/         # 本目录（compose + 脚本）
├── Go-Frontend-Core/
│   ├── dist/                   # 构建产物
│   ├── deploy/nginx.conf
│   └── ...
└── NKUI/
    └── Vue3/
```

> 本文假设路径是 `/opt/allinost`。实际不同就改 `deploy/runtime/.env` 的 `ALLINOST_ROOT`。

## 2. 前置检查

```bash
# Docker Compose v2
docker compose version

# 1panel-network 必须已由 1Panel 创建
docker network ls | grep 1panel-network

# 确认 PG / Redis 在 1panel-network 里的容器名或别名
docker network inspect 1panel-network \
  --format '{{range .Containers}}{{.Name}} {{end}}'

# 确认这些容器在运行
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
```

如果 PostgreSQL 容器名不是 `pgsql`，把实际名字填到 `PG_HOST`。容器之间用的是 **容器名/网络别名 + 容器端口**，不是宿主机 IP。

## 3. 两份 `.env` 的分工

| 文件 | 作用 | 放什么 |
|---|---|---|
| `Go-Backend-Core/.env` | 应用自己的配置 | JWT、加密主密钥、OAuth、S3、日志等 |
| `deploy/runtime/.env` | Compose 编排/接线 | PG/Redis 容器名、对外域名、发布端口、前端构建变量 |

```bash
cd /opt/allinost/Go-Backend-Core

# 应用密钥（必须存在；缺失时 bind mount 会创建成目录，应用会报“加载 .env 失败”）
cp .env.example .env
vi .env

# 编排参数
cp deploy/runtime/.env.example deploy/runtime/.env
vi deploy/runtime/.env

# 校验 compose 能否正确解析（缺 PG_USER/PG_PASSWORD 等会在这里报错）
cd deploy/runtime && docker compose config >/dev/null
```

`deploy/runtime/.env` 关键项：

```dotenv
ALLINOST_ROOT=/opt/allinost

PG_HOST=pgsql                      # 1panel-network 里的 PG 容器名/别名
PG_PORT=5432
PG_USER=GoBackendCoreDatabase
PG_PASSWORD='真实密码'
PG_DB=GoBackendCoreDatabase
PG_SEARCH_PATH=gobackendcore,public

REDIS_ADDR=redis:6379
REDIS_PASSWORD=''

SERVER_PUBLIC_BASE_URL=https://your.domain.com
FRONTEND_PORT=8080                 # 1Panel 反代到 127.0.0.1:8080
TARGETARCH=amd64                   # ARM NAS 改成 arm64
```

说明：

- `APP_PROFILE` 在 compose 里固定为 `deploy`，避免仓库 `.env` 里的 `APP_DEV_*` / `APP_HOST_*` 把容器内 PG 地址覆盖成 EasyTier IP。
- Compose 的 `environment` 优先于挂载进去的 `.env`（应用用 `godotenv.Load`，不会覆盖已存在的环境变量）。
- 密码含 `#`、`$`、空格时，`deploy/runtime/.env` 里用单引号包住。
- 1panel-network 内的 PG 一般不走 TLS：在 `Go-Backend-Core/.env` 里保持 `APP_DATABASE_POSTGRES_MAIN_SSLMODE=disable`。

## 4. 首次构建

只跑一次性构建容器，不产生镜像：

```bash
cd /opt/allinost/Go-Backend-Core/deploy/runtime

docker compose --profile build run --rm backend-build
docker compose --profile build run --rm frontend-build
```

产物：

```
/opt/allinost/Go-Backend-Core/bin/server
/opt/allinost/Go-Backend-Core/bin/v3admin
/opt/allinost/Go-Frontend-Core/dist/
```

后端编译使用命名卷 `go_mod_cache` / `go_build_cache`，前端使用 `npm_cache` / `frontend_node_modules`，第二次构建会快很多。前端构建时会把 NKUI 复制到一次性容器的 `/NKUI/Vue3`，不会在宿主机 NKUI 目录里留下 `node_modules` 软链。

## 5. 首次启动与初始化

### 5.1 启动后端（先不启动前端）

```bash
docker compose up -d backend
docker compose logs -f backend
```

后端会：

- 连接 `1panel-network` 内的 PostgreSQL；
- 自动 `CREATE SCHEMA IF NOT EXISTS gobackendcore`；
- 创建 `_migrations` 表；
- 监听 `29090`（业务 API）和 `29092`（Swagger/健康检查）。

> 若 PG 账号没有建 schema 权限，先在 PG 里手工执行
> `CREATE SCHEMA IF NOT EXISTS gobackendcore AUTHORIZATION <用户名>;`，
> 否则后面的迁移接口会失败。

健康检查：

```bash
curl -fsS http://127.0.0.1:29090/api/v1/health/ping
# 或
docker compose exec backend wget -qO- http://127.0.0.1:29090/api/v1/health/ping
```

### 5.2 执行数据库迁移（仅首次）

```bash
curl -fsS -X POST http://127.0.0.1:29090/api/v1/migrate/schema/migrate
```

返回 `applied` / `files` 即成功。当前版本该接口没有鉴权，所以 `29090` 默认只绑 `127.0.0.1`，不要直接暴露公网。

### 5.3 创建管理员

`v3admin` 会创建用户并分配 `admin` 角色：

```bash
docker compose exec -e V3_ADMIN_PASSWORD='至少8位的强密码' \
  backend /app/bin/v3admin -username admin -nickname 管理员
```

> 必须先在 5.2 执行迁移，`users` 表存在后 `v3admin` 才能工作。

### 5.4 启动前端

方式 A（保留 `frontend` nginx 容器）：

```bash
docker compose --profile frontend-nginx up -d frontend
curl -I http://127.0.0.1:8080/
```

方式 B（OpenResty 直接托管 `dist`）：**跳过这一步**，按第 6 节把 `dist` 同步到 1Panel 站点目录。

浏览器访问 `http://服务器IP:8080` 先验证，再交给 1Panel 反代 + HTTPS。

## 6. 已有 OpenResty / 1Panel 时怎么接

可以。两种方式任选，**方式 A 最省事**。

### 方式 A（推荐）：保留 `frontend` 容器，OpenResty 只做反向代理

`frontend` 容器里的 nginx 已经处理了 SPA 回退、`/api/` 反代、静态缓存、上传大小。OpenResty 只负责域名、TLS、限流/日志。

启动前端容器：

```bash
docker compose --profile frontend-nginx up -d frontend
```

先看 OpenResty 的网络模式：

```bash
# 容器名按实际替换，通常是 1Panel-openresty-xxx
docker ps --format '{{.Names}}' | grep -i openresty
docker inspect <openresty容器名> \
  --format '{{.HostConfig.NetworkMode}}'
```

然后 1Panel → 网站 → 反向代理，目标填：

| OpenResty 网络模式 | 反代目标 |
|---|---|
| `host` | `http://127.0.0.1:8080` |
| 和前端同在 `1panel-network` | `http://gofrontendcore:80` |
| 其他 bridge 网络 | 先把 OpenResty 接入 `1panel-network`，再用 `http://gofrontendcore:80` |

证书/HTTPS 由 1Panel 管。前端容器不用改任何配置。

### 方式 B：不要 `frontend` 容器，OpenResty 直接托管 `dist`

适合想少一个容器、由 1Panel 统一管静态站点的情况。**后端仍然用本 compose**，只是不再启动 `frontend`。

1. 仍然只跑前端构建（不产生镜像）：

   ```bash
   cd /opt/allinost/Go-Backend-Core/deploy/runtime
   docker compose --profile build run --rm frontend-build
   ```

2. 1Panel 创建“静态网站”，本机站点目录为：

   ```text
   /vol2/1000/Server/1Panel/1panel/www/sites/app.example.com/index
   ```

   以 1Panel 页面显示的“网站目录”为准。

3. 把 `dist` 同步进去（`ROOT` 改成你的三个仓库父目录；用脚本则无需手动）：

   ```bash
   ROOT=/opt/allinost
   SITE_ROOT=/vol2/1000/Server/1Panel/1panel/www/sites/app.example.com/index
   rsync -a --delete "$ROOT/Go-Frontend-Core/dist/" "$SITE_ROOT"/
   ```

   > `--delete` 会删除网站目录里 `dist` 之外的文件（脚本默认保留 `.well-known` /
   > `.user.ini` / `.htaccess`）。如果该目录还放了别的东西，去掉 `--delete`，或先备份。

4. SPA 回退（1Panel 的“伪静态”或网站配置文件）：

   ```nginx
   location / {
       try_files $uri $uri/ /index.html;
   }
   ```

5. 加 `/api/` 反向代理。本机 OpenResty 已确认在 `1panel-network`，目标填：

   ```text
   http://gobackendcore:29090
   ```

   > 末尾不要带 `/`，否则 nginx 会改写路径，后端收不到 `/api/v1/...`。
   > 代理路径填 `/api`，不要只填 `/`。

   如果直接改 nginx 配置，建议用变量 + Docker DNS，避免后端重建后 IP 变化：

   ```nginx
   location /api/ {
       resolver 127.0.0.11 valid=10s ipv6=off;
       set $backend http://gobackendcore:29090;
       proxy_pass $backend;
       proxy_http_version 1.1;
       proxy_set_header Host $host;
       proxy_set_header X-Real-IP $remote_addr;
       proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
       proxy_set_header X-Forwarded-Proto $scheme;
       proxy_read_timeout 300s;
       proxy_send_timeout 300s;
   }
   ```

   如果用 1Panel 的反向代理 UI 写的是固定 `proxy_pass http://gobackendcore:29090;`，
   后端容器重建后需要 reload 一次 OpenResty：

   ```bash
   docker exec <openresty容器名> openresty -s reload
   ```

   本仓库已提供可直接参考的 location 片段（不含 `server{}` / `root`，避免覆盖 1Panel 生成的配置）：

   [`openresty/app.example.com.locations.conf`](openresty/app.example.com.locations.conf)

6. 上传大小与后端对齐（网站配置里加）：

   ```nginx
   client_max_body_size 1024m;
   ```

7. 部署后验证：

   ```bash
   curl -I https://app.example.com/
   curl -fsS https://app.example.com/api/v1/health/ping
   docker exec <openresty容器名> openresty -t
   ```

8. `frontend` 服务已经放进 `frontend-nginx` profile，默认 `docker compose up -d` 不会启动它；
   如果之前手动启动过，再清理：

   ```bash
   docker compose stop frontend 2>/dev/null || true
   docker compose rm -f frontend 2>/dev/null || true
   ```

升级前端时用（脚本已内置本机站点目录）：

```bash
cd /opt/allinost/Go-Backend-Core/deploy/runtime
./upgrade-openresty.sh
```

> 站点目录不同则：`SITE_ROOT=/path/to/site/index ./upgrade-openresty.sh`。
> 仓库父目录不是脚本上三级则：`ALLINOST_ROOT=/path/to/parent ./upgrade-openresty.sh`。
> 只升前端时，只跑 `frontend-build` 再把 `dist` 同步到站点目录即可，不必重启后端。

> 如果 OpenResty 不在 `1panel-network`，又不想改它的网络：把后端 `BACKEND_BIND` 改成 `0.0.0.0`，
> OpenResty 反代到宿主机内网 IP:29090，并用防火墙限制来源。不推荐直接暴露公网。

后端 `29090` 不发布公网：n8n / OpenClaw / LangBot 等容器直接访问 `http://gobackendcore:29090` 即可。若确实需要宿主机直连，改 `BACKEND_BIND=0.0.0.0` 并自行加防火墙/白名单。

> 使用 `login3rd` 远程登录 WebSocket 时，需要在 `Go-Frontend-Core/deploy/nginx.conf` 的 `/api/` 段补上 `Upgrade` / `Connection` 头；普通 API 不需要。用 OpenResty 直接托管时同理。

## 7. 日常升级

```bash
# 1. 更新源码（三个仓库都要，NKUI 有改动时尤其别漏）
cd /opt/allinost/Go-Backend-Core   && git pull
cd /opt/allinost/Go-Frontend-Core && git pull
cd /opt/allinost/NKUI              && git pull

# 2. 重新编译 + 重建运行容器
cd /opt/allinost/Go-Backend-Core/deploy/runtime
./upgrade.sh
```

> 采用第 6 节“方式 B（OpenResty 直接托管 dist）”时，把最后一步换成：
> `./upgrade-openresty.sh`（脚本已内置 `/vol2/1000/Server/1Panel/1panel/www/sites/app.example.com/index`）。

`upgrade.sh` 等价于：

```bash
docker compose --profile build run --rm backend-build
docker compose --profile build run --rm frontend-build
docker compose --profile frontend-nginx up -d --force-recreate backend frontend
```

因为二进制和 `dist` 都是宿主机卷，**不需要** `docker build` / `docker push` / `docker pull` 业务镜像。

> 前端重建 `dist` 的几秒内，旧页面可能遇到个别静态资源 404；构建完成后浏览器强刷即可。要严格零中断可改成 `dist-<版本>` 目录 + 切换 nginx `root`/软链。

如果有新的数据库迁移，升级后再执行一次：

```bash
curl -fsS -X POST http://127.0.0.1:29090/api/v1/migrate/schema/migrate
```

### 只改前端 / 只改后端

```bash
# 只升后端
docker compose --profile build run --rm backend-build
docker compose up -d --force-recreate backend

# 只升前端（方式 A）
docker compose --profile build run --rm frontend-build
docker compose --profile frontend-nginx up -d --force-recreate frontend

# 只升前端（方式 B，OpenResty 直接托管）
./sync-frontend-openresty.sh
```

## 8. 常用运维命令

```bash
cd /opt/allinost/Go-Backend-Core/deploy/runtime

docker compose ps
docker compose logs -f --tail=200 backend
docker compose logs -f --tail=200 frontend
docker compose restart backend
docker compose down                 # 停止（保留命名卷）
docker compose down -v              # 连编译缓存/依赖卷一起删（慎用）
```

查看容器内实际拿到的 PG 配置：

```bash
docker compose exec backend env | grep -E 'APP_DATABASE_POSTGRES_MAIN|APP_REDIS_MAIN'
```

进入运行容器排查：

```bash
docker compose exec backend sh
# 容器内可直接用 wget / ping / nc（golang:alpine 带 busybox）
```

## 9. 可选：浏览器采集

`chrome-browser` 默认不启动：

```bash
docker compose --profile chrome up -d chrome-browser
```

已有 browserless 时，把 `deploy/runtime/.env` 的 `CHROME_REMOTE_URL` 指向已有容器（例如 `ws://browserless:3000`），不要重复启动。

## 10. 关键注意事项

1. **不要同时运行仓库根目录的 `docker-compose.yml`**  
   那份 compose 会构建/拉取 `ghcr.io/allinost/go-backend-core`，并占用同名容器 `go-backend-core` / `chrome-browser`。本方案用的是 `deploy/runtime/docker-compose.yml`。

2. **容器名冲突**  
   首次切换前先删掉旧容器：
   ```bash
   docker rm -f go-backend-core go-frontend-core chrome-browser 2>/dev/null || true
   ```

3. **网络别名**  
   后端必须保留 `gobackendcore` 别名，前端 nginx 写死了 `http://gobackendcore:29090`。改服务名时要同步改 `Go-Frontend-Core/deploy/nginx.conf`。

4. **时区**  
   运行镜像用 `golang:1.26-alpine`，本身不带 tzdata，所以 compose 挂载了宿主机的 `/etc/localtime` 和 `/usr/share/zoneinfo`。宿主机是 Linux 时直接可用。

5. **文件属主**  
   构建容器以 root 运行，`bin/`、`dist/`、`data/`、`logs/` 可能属于 root。需要宿主机用户编辑时：
   ```bash
   sudo chown -R "$USER":"$USER" \
     /opt/allinost/Go-Backend-Core/{bin,data,logs} \
     /opt/allinost/Go-Frontend-Core/dist
   ```

6. **`config.yaml` 热加载**  
   compose 里设了 `APP_CONFIG_WATCH=false`。改完 `config.yaml` 执行 `docker compose restart backend` 最稳妥。

7. **PG 连不上**  
   先确认容器在同一网络：
   ```bash
   docker compose exec backend wget -qO- --timeout=3 http://gobackendcore:29090/api/v1/health/ping
   docker compose exec backend nc -zv pgsql 5432
   ```
   再把 `PG_HOST` 改成 `docker network inspect` 里看到的实际名字。

8. **前端 404 / 白屏**  
   - 方式 A：确认 `Go-Frontend-Core/dist/index.html` 存在，且构建日志没有 Vite 报错。nginx 只读挂载 `dist`，构建完成后无需重启 nginx 也可生效；浏览器强刷即可。  
   - 方式 B：确认 `dist` 已同步到 `/vol2/1000/Server/1Panel/1panel/www/sites/app.example.com/index`，并且 1Panel 站点的 `root` 指向该目录；文件权限至少 `644`、目录 `755`。

9. **改了 `APP_SERVER_PUBLIC_BASE_URL` 不生效**  
   设置页持久化的 `data/settings.json` 会覆盖环境变量（`settings.ApplyEarly`）。检查设置页里的“后端公开地址”，或删除/修正该文件后重启。

10. **管理端“新建迁移文件”失败**  
    `migrations/` 是只读挂载，属于安全设计；迁移 SQL 请在仓库里新增后重新挂载/重启，或临时改成 `:rw`。
