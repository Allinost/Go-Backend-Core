# Go-Backend-Core Release

- Commit: 8f73dad
- Branch: feature-V3
- Built: 2026-12-01
- Binary: `./server`（linux/amd64，CGO disabled，已 strip）

> 仓库内约定：Compose 文件和 Compose env 保持在 `release/docker/` 下。
> 部署到服务器时，再把这两个文件移动到 `release` 的同级目录使用。

## 1. 服务器最终目录

把 `release/` 放到 Compose 目录下，并把 `release/docker/` 里的两个文件移到 `release` 同级：

```text
/vol2/1000/Server/Docker/GoCore/
├── docker-compose.yml      # 从 release/docker/docker-compose.yml 移上来
├── .env                    # 从 release/docker/.env 移上来
├── data/                   # 运行时生成
├── logs/                   # 运行时生成
└── release/
    ├── server
    ├── config.yaml
    ├── .env                # 应用密钥，不要动
    ├── .env.example
    ├── migrations/postgres/
    ├── README.md
    └── docker/             # 传输用，移完后可删除
```

注意：

- `GoCore/.env` 是 **Compose 接线 env**（PG_USER、PG_PASSWORD、REDIS_* 等）。
- `GoCore/release/.env` 是 **应用密钥 env**（APP_JWT_SECRET、APP_CRYPTO_MASTER_KEY_HEX、RustFS 等）。
- 两份不要混。

## 2. 启动

```bash
cd /vol2/1000/Server/Docker/GoCore

docker compose config
docker compose up -d backend
docker compose logs -f backend
```

首次建表：

```bash
curl -X POST http://127.0.0.1:29090/api/v1/migrate/schema/migrate
```

健康检查：

```bash
curl http://127.0.0.1:29090/api/v1/health/ping
curl http://127.0.0.1:29090/api/v1/health/modules
```

## 3. 域名

- 前端：`https://go.hailong.site:8408`
- 后端：`https://gc.hailong.site:8408`

## 4. 注意

- `GoCore/.env` 和 `GoCore/release/.env` 含密码/密钥，不要提交到 Git。
- 复用当前数据库时 `PG_SEARCH_PATH=public`；新建专用 schema 时用 `gobackendcore,public`。
- `1panel-network` 必须已存在。
- 二进制为 linux/amd64；ARM 服务器需要重新编译。
