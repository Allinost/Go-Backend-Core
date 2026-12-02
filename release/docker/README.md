# 传输说明

仓库内这两个文件保持在 `release/docker/` 下，不要直接在这里启动。

部署到服务器时，把它们移到 `release` 的同级目录：

```text
docker-compose.yml
.env
```

移动后目录：

```text
GoCore/
├── docker-compose.yml
├── .env
├── data/
├── logs/
└── release/
    ├── server
    ├── config.yaml
    ├── .env
    └── migrations/
```

然后：

```bash
cd GoCore
docker compose config
docker compose up -d backend
```

`docker-compose.yml` 默认按 `./release/...` 查找二进制、配置、迁移和应用 env。
