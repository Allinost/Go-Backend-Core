# V3 部署手册（Go-Backend-Core）

> 适用：单机 PostgreSQL 18、Docker/二进制部署；L1 主机、L2 备份、ACloud 云服务器。

## 1. 前置

- Go 1.24+（构建机）
- PostgreSQL 18，数据库 `GoBackendCoreDatabase`
- Redis（L1/L2 本地）
- RustFS（固定在 ACloud）
- 反向代理/证书（1Panel 或 OpenResty，域名待定）

## 2. 关键 env

```env
APP_PROFILE=host
APP_DATABASE_POSTGRES_MAIN_HOST=${L1_INTRANET}
APP_DATABASE_POSTGRES_MAIN_PORT=58432
APP_DATABASE_POSTGRES_MAIN_USER=GoBackendCoreDatabase
APP_DATABASE_POSTGRES_MAIN_PASSWORD=...
APP_DATABASE_POSTGRES_MAIN_DBNAME=GoBackendCoreDatabase
APP_DATABASE_POSTGRES_MAIN_SEARCH_PATH=gobackendcore,public
APP_DATABASE_FAILOVER_MODE=manual
APP_CRYPTO_MASTER_KEY_HEX=...
# V3 业务模块均使用 PostgreSQL main，不再连接 MySQL
APP_DATABASE_MYSQL_MAIN_ENABLED=false
# SSH 指纹校验默认关闭；生产建议开启并维护 known_hosts
APP_OPS_SSH_KNOWN_HOSTS_ENABLED=false
APP_OPS_SSH_KNOWN_HOSTS_PATH=
# RustFS 故障时上传暂存 Redis，恢复后自动提交；Redis 也故障只影响文件接口
APP_OPS_STORAGE_STAGE_ENABLED=true
APP_OPS_STORAGE_STAGE_TTL=24h
APP_OPS_STORAGE_FLUSH_INTERVAL=30s
APP_OPS_STORAGE_STAGE_MAX_MB=64
APP_OPS_STORAGE_PRIMARY_TIMEOUT=10s
# 公网安全：可信反代 IP/CIDR（逗号分隔；默认空=忽略 XFF/X-Real-IP）
# 生产需按实际 OpenResty/网关来源配置，例如 172.18.0.1/32；不要填 0.0.0.0/0
APP_SERVER_TRUSTED_PROXIES=
# CORS 允许来源（逗号分隔；默认 * 兼容旧行为，生产建议明确前端来源）
APP_SERVER_CORS_ALLOWED_ORIGINS=*
# 健康调试接口 /health/info 与 /health/metrics 是否公开（默认 false：仅本机直连）
APP_HEALTH_EXPOSE_DEBUG=false
```

- `search_path` 必须包含专用 schema；应用账号无需 `public` 建表权限。
- `APP_CRYPTO_MASTER_KEY_HEX` 用于配置中心敏感项和主机凭据；丢失将无法解密。
- 对象存储（RustFS/MinIO）不阻塞启动；不可用时上传进入 Redis 暂存，恢复后自动提交。Redis 也不可用时仅 `/ops/rustfs/*` 文件接口报错，其余 API 正常。
- 暂存对象受 `APP_OPS_STORAGE_STAGE_TTL` 和 `APP_OPS_STORAGE_STAGE_MAX_MB` 限制；长时间故障请先恢复 RustFS 或扩容 Redis。
- L2 使用 `APP_PROFILE=backup`，PG/Redis 指向 `${L2_INTRANET}`。
- RustFS 始终在 ACloud，不随 L1/L2 切换。

## 3. 迁移

```http
POST /api/v1/migrate/schema/migrate
GET  /api/v1/migrate/schema/migrations
```

或启动后由 migrate 模块自动创建 schema 与 `_migrations`，再执行接口。

生产必须 `APP_DATABASE_AUTO_MIGRATE=false`，Schema 唯一由 `migrations/postgres` 管理。

## 4. 初始化管理员

```powershell
$env:V3_ADMIN_PASSWORD='至少8位密码'
go run ./cmd/v3admin -username admin -nickname 管理员
```

- 默认关闭自助注册；需要时在配置中心打开 `auth.allow_registration`。
- 登录失败锁定：`auth.login_max_failures` / `auth.login_lock_minutes`。

## 5. V3 台账

```powershell
go run ./cmd/v3ledger -dry-run
go run ./cmd/v3ledger
```

导入 61 任务/61 依赖，按 `code` 幂等。

## 6. V2 数据 bootstrap

```powershell
go run ./cmd/v3migrate plan
go run ./cmd/v3migrate dump -file backups/v3_bootstrap.json
go run ./cmd/v3migrate rehearsal -file backups/v3_bootstrap.json -schema v3_rehearsal_check
go run ./cmd/v3migrate load -file backups/v3_bootstrap.json
go run ./cmd/v3migrate verify
go run ./cmd/v3migrate report -out reports/v3_bootstrap_report.md
```

- 先演练，再正式 load。
- allowlist 外业务表默认拒绝。
- 行数/孤儿关联/FK 由 verify/rehearsal 校验。

## 7. 健康检查

```http
GET /api/v1/health/ping
GET /api/v1/health/health
GET /api/v1/health/metrics
GET /api/v1/health/modules
```

- 主 API：`:29090`
- 调试/Swagger/health：`:29092`
- 反向代理只需暴露 `:29090` 的业务 API 与必要静态资源。
- `/api/v1/health/ping`、`/health/health`、`/health/modules` 公开可用；`/health/info` 与 `/health/metrics` 默认仅允许无转发头的本机回环直连，公网/反代匿名访问返回 403。内网监控需开启 `APP_HEALTH_EXPOSE_DEBUG=true` 并限制 `29092` 仅内网可达，或在 OpenResty 侧额外拒绝公网访问。
- 安全头与 CORS、TrustedProxies 配置及生产建议见 [`docs/deployment.md`](../../../deployment.md)。

## 8. 备份

```bash
export PGHOST=... PGPORT=... PGUSER=... PGDATABASE=... PGPASSWORD=...

# 冷备份
./scripts/pg-backup.sh

# 恢复演练：恢复到临时库，校验后自动删除
CONFIRM_RESTORE_DRILL=YES ./scripts/pg-restore-drill.sh backups/postgres/xxx.dump

# 正式恢复（危险）
CONFIRM_RESTORE=YES ./scripts/pg-restore.sh backups/postgres/xxx.dump
```

详见 `docs/runbooks/v3-backup-restore.md`。

## 9. 维护切换

```http
GET  /api/v1/ops/maintenance
POST /api/v1/ops/maintenance/start
POST /api/v1/ops/maintenance/end
```

- `shutdown`：停 L1，直接回 L1。
- `migrate_return`：L1→L2 同步确认，结束前 L2→L1 反向同步确认。
- `migrate_no_return`：L2 长期运行，L1 退役。
- 不做运行中热切连接；L2 上以 `APP_PROFILE=backup` 启动 V3。

## 10. 多主机台账

```http
GET/POST /api/v1/ops/hosts
GET/PUT/DELETE /api/v1/ops/hosts/:id
POST /api/v1/ops/hosts/:id/test
GET /api/v1/ops/hosts/:id/status
```

- 凭据 AES-GCM 加密，接口只回 `credential_hint`。
- V3.0 状态采集只执行固定白名单命令；known_hosts 指纹校验后续补。
