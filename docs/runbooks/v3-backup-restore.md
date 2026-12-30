# V3 PostgreSQL 备份与恢复 Runbook

## 目标

- 每日冷备份 V3 数据库 `GoBackendCoreDatabase`（L1）。
- 备份失败告警，保留 14 天。
- 每季度至少一次恢复演练（在 rehearsal schema 或临时库）。
- 维护切换前必须手动备份。

## 环境变量

```bash
export PGHOST=10.144.144.10
export PGPORT=58432
export PGUSER=GoBackendCoreDatabase
export PGDATABASE=GoBackendCoreDatabase
export PGPASSWORD='...'
export BACKUP_DIR=/data/backups/postgres
export RETENTION_DAYS=14
```

## 备份

```bash
./scripts/pg-backup.sh
```

输出：

```
$BACKUP_DIR/GoBackendCoreDatabase-YYYYmmdd-HHMMSS.dump
$BACKUP_DIR/...dump.sha256
```

建议 cron（生产仍需 ops 确认部署并验证每日执行/失败告警/14 天清理）：

```cron
15 3 * * * cd /opt/go-backend-core && . ./.env && ./scripts/pg-backup.sh >> logs/pg-backup.log 2>&1
```

## 恢复演练

建议每月至少一次，恢复到临时库后自动删除，不影响生产库：

```bash
CONFIRM_RESTORE_DRILL=YES ./scripts/pg-restore-drill.sh /data/backups/postgres/xxx.dump
```

- 自动创建 `${PGDATABASE}_drill_<ts>` 临时库
- 校验 sha256（存在 `.dump.sha256` sidecar 时；`pg-backup.sh` 会自动生成）
- 执行 `pg_restore`
- 校验 schema：默认自动探测含 `users` 表的 schema（生产为 `public`），也可用 `PGSCHEMA` 显式指定
- 检查表数量、`_migrations` 版本、`users` 行数
- 默认自动 `dropdb`；设置 `PGDRILL_KEEP=YES` 可保留临时库排查

## 恢复

危险操作，必须显式确认：

```bash
CONFIRM_RESTORE=YES ./scripts/pg-restore.sh /data/backups/postgres/xxx.dump
```

- 恢复会 `--clean --if-exists`，覆盖同名对象。
- 生产恢复前先停 V3 应用，避免连接占用。
- 恢复后执行：
  - `POST /api/v1/migrate/schema/migrate` 确认迁移版本
  - `go run ./cmd/v3migrate verify` 或业务冒烟
  - 健康检查 `/api/v1/health/health`

## 演练

1. 在临时 schema 或临时库执行恢复。
2. 对比关键表行数：`v3migrate plan` / `report`。
3. 记录演练时间、备份文件、耗时、异常。
4. 演练记录归档到项目台账。

## 与维护模式的关系

- `migrate_return`：开始维护前备份 L1；结束维护前完成 L2→L1 反向同步。
- `migrate_no_return`：开始维护前备份 L1；L2 成为主库后重新配置备份任务。
- `shutdown`：短停机可不恢复，但必须保留维护前备份。
