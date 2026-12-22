# 可观测性与告警（WFO-32）

> 代码：`zzz/observability`
> 宿主：`internal/modules/ops`（作为运维模块子域挂载，不再注册独立顶层模块）
> 路由：`/api/v1/ops/observability`（原 `/api/v1/zzz-observability` 已移除）
> 迁移：`migrations/postgres/044_observability.sql`
> 权限：`observability.read`、`observability.update`（editor 默认全量，viewer 只读，管理员通配权限可用）
> 目标：统一汇总财务健康、调度任务、备份任务、IA 导入待复核与告警状态，提供 Prometheus 指标、Webhook 告警扫描及 MCP/OpenClaw 工具。
> 前端入口（2026-12-17）：已融入 `/ops/status?tab=observability`（系统状态 → 可观测性与告警），旧 `/modules/zzz/observability` 路由重定向；2026-12-21 起后端作为 `ops` 子域挂载于 `/api/v1/ops/observability/*`，原顶层模块与旧路由已移除。
> 跨模块依赖（2026-12-21）：状态聚合所需的财务健康服务通过 `zzz-asset` 宿主导出的 `GetFinanceHealthService` 动态读取；`ops` 负责权限播种、集成动作注册与调度任务注册。

---

## 1. API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/ops/observability/status` | `observability.read` | 统一状态快照 |
| GET | `/api/v1/ops/observability/alerts?limit=50` | `observability.read` | 告警状态记录（按更新倒序，limit 1–200） |
| POST | `/api/v1/ops/observability/alerts/scan` | `observability.update` | 立即执行一次告警扫描并发送 Webhook |
| GET | `/api/v1/ops/observability/metrics` | `observability.read` | Prometheus 文本指标 |

### 1.1 状态快照字段

- `generated_at` / `status`：`ok` 或 `degraded`
  - `degraded` 条件：财务健康存在 `critical/error` finding，或近 24 小时存在失败备份任务，或调度日志存在 `failed/timeout`
- `finance_health`：调用财务健康服务全量检查，返回 `available/categories/summary`（critical/error/warning/info/total/open/dismissed）；服务不可用或检查失败写入 `warnings`
- `scheduler`：`tasks_active/tasks_paused` 与近 24 小时执行日志 `logs_success_24h/logs_failed_24h/logs_timeout_24h/logs_running`
- `backups`：近 24 小时按状态统计 `pending/running/success/failed`，以及最近 10 条失败任务 `recent_failed`（id/type/error/finished_at）
- `import_review`：`needs_review_rows`（`zzz_ia_import_row.status='needs_review'`）与 `batches`
- `alerts`：`tracked_keys`、`sent_24h`、`last_sent_at`

### 1.2 Prometheus 指标

`GET /api/v1/ops/observability/metrics` 实时采集并输出（namespace `go_backend_core`，subsystem `observability`）：

- `go_backend_core_observability_finance_health_findings{severity="critical|error|warning|info"}`
- `go_backend_core_observability_backup_jobs{status="pending|running|success|failed"}`
- `go_backend_core_observability_scheduler_task_logs_24h{status="success|failed|timeout|running"}`
- `go_backend_core_observability_import_review_pending_rows`
- `go_backend_core_observability_alerts_sent_24h`

---

## 2. 告警扫描与去重

### 2.1 触发方式

- 调度任务 `observability_alert_scan`：模块初始化时自动注册到 centralized scheduler，间隔 `15m`，超时 120s。
- 手动：`POST /api/v1/ops/observability/alerts/scan`。
- MCP/OpenClaw：`observability.alerts.scan`（写动作）与 `observability.status`（只读）。

### 2.2 扫描内容

1. 财务健康 `critical` / `error` 且未忽略的 findings：
   - `alert_key = finance_health:<code>:<entity_type>:<entity_id>`
   - `data_hash = finding.data_hash`（finding 数据变化会生成新哈希重新告警）
2. 近 24 小时失败的 `zzz_backup_job` 任务：
   - `alert_key = backup_failed:<job_id>`
   - `data_hash = sha256(job_id|type|error|finished_at)`

### 2.3 发送策略

- 通过 Webhook 服务按标签 `observability` 匹配活跃配置发送 Markdown 消息，来源 `source=observability`。
- 冷却/去重：同一 `alert_key + data_hash` 成功发送后 12 小时内不重复发送；数据变化（新 `data_hash`）会重新告警。
- 无可用 Webhook 目标（未配置标签 `observability`）时不报错、不阻塞，返回 `no_webhook_target=true`，不计为失败且不写入冷却状态（下次继续尝试）。
- 失败会记录 `last_error` 与 `attempts`，下次扫描重试；成功写入 `webhook_sent=true` 与 `last_sent_at`。
- 状态表：`zzz_observability_alert_state`（唯一索引 `(alert_key, data_hash)`）。

---

## 3. 测试状态

- 单元测试（`zzz/observability/observability_test.go`）：
  - `TestSnapshotDegradedLogic`：degraded 判定边界
  - `TestAlertFormatAndHash`：财务健康/备份告警标题与 Markdown 内容、哈希稳定性与变化
  - `TestSeedPermissionsObservability`：权限 seed（保留其他模块权限；viewer 只读；editor 全部权限）
  - `TestRegisterActionsObservability`：集成动作注册/作用域/写标记
  - 全部通过；`go build ./...`、`go test -short ./zzz/observability` 通过
- PG 测试（`zzz/observability/observability_pg_test.go`）：`TestObservabilitySnapshotPostgres` 覆盖无财务健康服务告警快照、调度任务/失败日志、失败备份任务、告警状态保存与快照统计；2026-12-17 开发库应用迁移 044 后执行通过（完整 `./zzz/observability` PG 包 51.7s；修正测试中 raw SQL 占位符为 `$1/$2`）。本地真实页面回归 `/modules/zzz/observability`（390/1366/3840）通过；生产待部署验收。
- 生产（2026-12-17 验收通过）：数据库 applied=44；`/ops/observability/status` 200（status=ok）、`/alerts` 200、`/metrics` 含 `go_backend_core_observability_*`；调度任务含 `observability_alert_scan`（15m active）；`POST /alerts/scan` 执行成功（当前无告警）；已将生产 `Gogs` 飞书 Webhook 配置标签 `["scheduler","observability"]` 并通过 `POST /webhook/send` 实测 `success=1`（投递日志 id=120 success）；管理员/viewer 生产页面回归通过（viewer 无立即扫描按钮）。
- 前端页面（本地实现）：`Go-Frontend-Core` 新增「可观测性」页面（路由 `/modules/zzz/observability`，侧边栏配置迁移至 v10）：整体状态与警告、财务健康/调度/备份/导入待复核/告警快照卡片、失败备份任务明细、告警状态列表（limit 20–200）、立即扫描告警（按 `observability.update` 显隐，展示 scanned/sent/skipped/failed/no_webhook_target 与错误）、Prometheus 指标文本查看与重新采集；`npm run typecheck`、`npm run build`（14.54s，1604 modules）通过；真实页面联调与权限验收待网络恢复后执行。
