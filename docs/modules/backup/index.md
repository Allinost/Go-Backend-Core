# 备份导出与恢复演练（backup）

> 代码：`internal/modules/backup`
> 路由：`/api/v1/backup`
> 迁移：`migrations/postgres/033_backup_job.sql`
> 权限：`ops.backup.read`、`ops.backup.execute`
> 定位：在 Go-Core 既有 PostgreSQL + RustFS 架构上提供模块化导出包、manifest/checksum、异步任务与只读恢复 dry-run；不引入 SQLite/Tauri/本地优先架构。
> 前端入口（2026-12-17）：已融入 `/ops/maintenance?tab=backup`（系统维护 → 备份与恢复演练），旧 `/modules/zzz/backup` 路由重定向；管理员权限要求不变。

---

## 1. 设计原则

- 复用 `internal/services/migrate` 的 PostgreSQL 适配器与 JSON dump 能力，不另建存储格式。
- 导出产物写入对象存储（生产优先 RustFS，其次 MinIO；未配置对象存储时开发环境使用内存存储并告警）。
- 导出为异步任务，状态持久化在 `zzz_backup_job`；恢复 dry-run 为同步只读校验并写入任务历史，不写业务数据。
- 按逻辑模块导出：`asset`（含退休/再平衡/目标/预算/健康）、`wellness`、`webhook`、`ops`（可观测性/运维/服务导航）、`integration`、`finance`、`ia`、`food`、`development`、`auth`、`login3rd`、`shopchecker`、`geo`、`goodser`、`system`。
- 默认仅管理员通配权限可调用；`ops.backup.read/execute` 为后续细粒度授权保留。
- 不吸收 Wealthfolio 的 SQLite/Tauri/本地优先、Activity 替代复式账本、桌面 Addon SDK、自建券商聚合等不建议部分。

---

## 2. API

前缀：`/api/v1/backup`

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/modules` | `ops.backup.read` | 返回逻辑模块与表目录 |
| POST | `/exports` | `ops.backup.execute` | 创建异步导出任务；body `{ "modules": ["asset", "auth"], "password": "可选，至少 8 字符" }`，`modules` 为空或 `all` 表示全量；`password` 非空时启用加密 |
| GET | `/jobs?type=&status=&page=&page_size=` | `ops.backup.read` | 分页查询任务 |
| GET | `/jobs/:id` | `ops.backup.read` | 查询任务详情，`report` 为导出 manifest 或 dry-run 报告 |
| GET | `/jobs/:id/artifact?part=manifest\|data` | `ops.backup.read` | 获取 15 分钟有效的产物签名下载地址（对象存储需支持预签名） |
| POST | `/restore/dry-run` | `ops.backup.execute` | body `{ "manifest_key": "backup/exports/1/manifest.json", "password": "" }`；加密备份需传 `password`；只读校验并返回报告 |

> Swagger 覆盖：上述 6 条路由（`GET /modules`、`POST /exports`、`GET /jobs`、`GET /jobs/{id}`、`GET /jobs/{id}/artifact`、`POST /restore/dry-run`）均已补充 `@Summary/@Tags/@Accept/@Produce/@Param/@Success/@Failure/@Router` 与 `@Security BearerAuth` 注解，权限要求写入接口说明，并随 `api/swagger/swagger.json` 重建发布。

### 2.1 导出流程

1. `POST /exports` 校验模块并创建 `pending` 任务，立即返回任务 ID。
2. 后台将任务置为 `running`，按模块表清单调用 `migrate.Dump` 生成 JSON 数据。
3. 计算每表行数、每表 SHA256、模块汇总 SHA256、总行数与归档 SHA256，生成 manifest。
   - 指定 `password` 时：使用随机 16 字节盐 + scrypt(N=32768,r=8,p=1) 派生 256 位密钥，AES-256-GCM 加密归档（`nonce || ciphertext`）；密码仅保存在服务内存直到任务执行并立即清除，不写入数据库或日志；manifest 记录 `encrypted=true`、`encryption_salt`（base64）、加密后归档大小与 SHA256。
4. 上传 `backup/exports/<job_id>/data.json` 与 `backup/exports/<job_id>/manifest.json`；加密归档以 `application/octet-stream` 上传并带 `encrypted=true` 元数据。
5. 任务更新为 `success`（含表数/行数/大小/checksum/manifest 报告）或 `failed`（含错误信息）。

### 2.2 manifest 结构（manifest.json）

```json
{
  "schema_version": "backup-export/v1",
  "format": "json",
  "created_at": "2026-12-16T09:00:00Z",
  "created_by": "goodser-integration",
  "db_type": "postgres",
  "migration_version": 32,
  "modules": ["asset", "auth"],
  "module_summaries": [
    { "name": "asset", "tables": ["zzz_asset_account"], "row_count": 2, "sha256": "…" }
  ],
  "tables": [
    {
      "name": "zzz_asset_account",
      "module": "asset",
      "row_count": 2,
      "columns": ["currency", "id", "name"],
      "sha256": "…"
    }
  ],
  "total_tables": 2,
  "total_rows": 3,
  "archive_size": 210,
  "archive_sha256": "…",
  "data_key": "backup/exports/1/data.json",
  "encrypted": false,
  "encryption_salt": "",
  "signature_alg": "hmac-sha256",
  "signature": "…64 位十六进制 HMAC-SHA256…"
}
```

#### manifest 完整性与签名

- 导出时若服务端配置了 `crypto.master_key_hex`（32 字节、64 个十六进制字符，与字段加密主密钥同源），自动为 manifest 写入 `signature_alg`（当前固定 `hmac-sha256`）与 `signature`（64 位十六进制）。
- 签名密钥派生：`HMAC-SHA256(masterKey, "backup-export/manifest-signing/v1")` 做域分离，避免与 AES-GCM 字段加密直接复用密钥；密钥仅驻留服务内存，不写入 manifest、日志或任务报告。
- 规范化负载：将 manifest 副本的 `signature`、`signature_alg` 清空后按结构体字段稳定顺序 `json.Marshal`，覆盖 `schema_version/format/created_at/created_by/db_type/migration_version/modules/module_summaries/tables/total_tables/total_rows/archive_size/archive_sha256/data_key/encrypted/encryption_salt` 等全部字段；HMAC 结果以十六进制写入 `signature`。
- 旧密钥轮换验签：复用既有 `crypto.old_keys`（`map[int]string`，键为旧密钥版本号，值为 32 字节、64 个十六进制字符的旧主密钥，与字段加密共用旧密钥配置），每个旧密钥按同一 label `backup-export/manifest-signing/v1` 派生出旧签名密钥。新导出始终只用当前 `crypto.master_key_hex` 签名（manifest 不新增密钥版本字段）；dry-run 验签先尝试当前密钥，不匹配时按版本号升序依次尝试 `old_keys` 派生的旧密钥，全部使用常量时间比较（`hmac.Equal`），任一匹配即通过且 `signature_verified=true`，全部不匹配返回 `ErrManifestInvalid`（签名校验失败）。
- `old_keys` 校验：任一旧密钥为空、非法 hex 或长度不是 32 字节时，模块初始化返回明确错误并包含版本号（如 `crypto.old_keys[3]`），错误信息不输出密钥明文；`crypto.master_key_hex` 为空但 `old_keys` 非空时同样初始化报错（要求同时配置当前主密钥，避免无当前密钥却用旧密钥验签的歧义配置），不会将旧密钥用于验签。
- 未配置 `crypto.master_key_hex` 时不签名（`signature`/`signature_alg` 省略），模块初始化记录告警；dry-run 跳过签名校验并记录日志，报告 `signature_verified=false`，旧无签名 manifest 可继续演练。
- 配置密钥后的 dry-run 强制验签：签名缺失、算法不支持（`signature_alg` 为空视为默认 `hmac-sha256`）、签名格式非法或 HMAC 不匹配（任一关键字段被篡改）均返回 `ErrManifestInvalid` 并记录 failed 任务；已签名 manifest 在未配置密钥的服务端同样拒绝（无法验签）。
- 兼容性策略：升级后若立即配置 `crypto.master_key_hex`，历史无签名 manifest 将无法通过 dry-run；需重新导出生成签名 manifest，或由持有密钥的离线流程补签后再演练。未配置密钥期间新旧 manifest 均可校验（旧备份不签名）。
- 主密钥轮换步骤：
  1. 将旧主密钥写入 `config.yaml` 的 `crypto.old_keys`（例如 `old_keys: { 1: "<旧主密钥hex>" }`），新主密钥写入 `crypto.master_key_hex`（部署环境通常由 `APP_CRYPTO_MASTER_KEY_HEX` 注入）。
  2. 重新加载/重启服务后，历史旧密钥签名 manifest 可正常 dry-run 且 `signature_verified=true`；此后新导出均使用新主密钥签名。
  3. 确认不再需要演练旧签名 manifest 后，从 `crypto.old_keys` 移除旧密钥并重新加载/重启，即完成轮换。
  - 配置说明：当前配置加载未内置 `APP_CRYPTO_OLD_KEYS_*` 到 `map[int]string` 的环境变量自动解析；如部署环境使用 `APP_CRYPTO_OLD_KEYS_<版本>` 等约定，需由部署/配置模板渲染为 `config.yaml` 中的 `crypto.old_keys` 映射后再加载。

### 2.3 恢复 dry-run 校验项

- `manifest_key` 必须严格匹配 `backup/exports/<job_id>/manifest.json`（正整数 job_id，拒绝路径穿越、反斜杠、查询串等），`data_key` 同样限制为 `backup/exports/<job_id>/data.json`。
- manifest `schema_version` 必须为 `backup-export/v1`；随后按 2.2 签名规则校验 manifest 完整性签名（配置密钥时强制签名，未配置密钥时仅接受无签名旧 manifest）；报告包含 `signature_verified`。
- `data_key` 必填；`modules`、`module_summaries` 与 `tables` 的模块清单/表清单/行数/校验和必须一致。
- 对象下载设置大小上限：manifest 4 MiB、归档 1 GiB，超限直接失败，避免无界读取。
- 下载归档后校验大小与 `archive_sha256`（加密备份先对密文校验）；失败直接报错并记录 failed 任务。
- 加密备份（`encrypted=true`）必须提供 `password`：缺少密码返回参数错误；密码错误/密文篡改/盐非法返回 manifest 无效并记录 failed 任务；解密后按明文校验表数据。
- 解析归档并逐表校验：表存在、行数一致、单表 SHA256 一致、归档不含未声明表、汇总一致。
- 对比目标库：`_migrations` 最大版本不低于备份版本，否则 `migration_compatible=false` 并写入 issues；目标版本更高写入 warnings。
- 逐表对比字段：目标库缺表/缺列写入 `missing_tables`/`column_diffs`/`issues` 且 `ok=false`；目标库额外列写入 warnings。
- dry-run 只调用只读查询（`GetTables`/`GetColumns`/`SELECT ... _migrations`），不执行写入、不修改业务表。

### 2.4 当前限制

- 加密备份采用口令派生密钥，密码丢失后无法恢复；最低 8 字符，推荐使用长随机口令并纳入密钥管理；尚未实现服务端托管密钥轮换。
- manifest 签名密钥复用 `crypto.master_key_hex` 派生，暂未提供独立于字段加密的备份签名密钥配置；主密钥轮换期间可将旧密钥放入 `crypto.old_keys` 继续验签历史 manifest（新导出始终用当前密钥签名），轮换完成且无旧 manifest 后可移除 `old_keys`。
- 任务重启恢复（pending 任务在进程重启后继续执行）时内存密码不会保留，届时需重新创建加密导出任务；当前导出为全量 JSON 快照，增量备份/定时恢复演练仍待后续迭代。
- dry-run 不与维护模式强制联动；生产恢复演练前仍需按运维手册进入维护/备份窗口，并使用 `scripts/pg-restore-drill.sh` 做目标临时库演练。

---

## 3. 数据表

`zzz_backup_job`

| 字段 | 说明 |
|---|---|
| `id` | 任务 ID |
| `type` | `export` / `restore_dry_run` |
| `status` | `pending` / `running` / `success` / `failed` |
| `modules` / `tables` | JSONB 模块与表列表 |
| `source_key` | dry-run 源 manifest 键 |
| `manifest_key` / `data_key` | 导出产物键 |
| `checksum` | 归档 SHA256 |
| `total_tables` / `total_rows` / `total_size` | 汇总信息 |
| `report` | JSONB 导出 manifest 或 dry-run 报告 |
| `created_by` / `created_at` / `started_at` / `finished_at` | 审计时间与操作人 |

---

## 4. 恢复演练手册

1. 管理员调用 `GET /api/v1/backup/modules` 确认模块目录。
2. `POST /api/v1/backup/exports` 创建导出任务，轮询 `GET /api/v1/backup/jobs/:id` 直到 `success`。
3. 在维护窗口或临时库上调用 `POST /api/v1/backup/restore/dry-run`，确认 `report.ok=true`、`checksum_verified=true`、`migration_compatible=true`。
4. 冷备份/物理恢复演练继续使用 `scripts/pg-restore-drill.sh`（临时库恢复、校验迁移版本与核心表后自动删除临时库）。
5. 记录演练报告：使用 [生产备份恢复演练报告模板](../../plans/production-backup-restore-drill-template.md)。
6. 涉及生产写入/测试数据只使用 `UATPROD-` 前缀并在验证后经 API 清理；不在生产直连数据库手工改业务数据。

---

## 5. 校验状态（2026-12-16，2026-12-21 补加密）

- 已通过：`go build ./...`、`go test -short ./internal/modules/backup ./cmd/server`，覆盖：
  - 2026-12-21 新增口令加密导出与 dry-run 解密：`TestStartExportJobEncryptedArchiveAndDryRun`（短密码拒绝、加密归档非明文 JSON、缺少密码 400、错误密码失败、正确密码 `ok=true/checksum_verified=true`、manifest 含 `encryption_salt`）；
  - 模块目录分类与未知模块拒绝；
  - 导出任务 pending/running/success、manifest 表清单/模块汇总/行数/checksum 与对象存储上传；
  - dry-run 正常通过、归档篡改校验失败并记录 failed 任务；
  - 目标库迁移版本落后、缺表、缺列、额外列的报告与只读性；
  - 全量导出、任务幂等与分页查询、权限播种幂等。
- 已通过（2026-12-16 网络恢复后复测）：`TestPostgresJobStoreCRUD`（PG，`-p 1`，约 50.6s；修正 JSONB 报告断言为反序列化校验）。
- 生产演练（2026-12-17 完成）：`POST /backup/exports`（modules=["auth"]）任务 id=1 success，`total_tables=6 / total_rows=323 / total_size=58124`，manifest/checksum 可读取；`POST /backup/restore/dry-run` 返回 `ok=true / checksum_verified=true / migration_compatible=true / warnings=[]`；管理员备份页面生产回归通过，viewer 访问 `/modules/zzz/backup` 被重定向到 `/dashboard`。全量导出（modules:[]）建议维护窗口执行。
- 前端页面（本地实现）：`Go-Frontend-Core` 新增「备份与恢复演练」页面（路由 `/modules/zzz/backup`，路由与侧边栏仅管理员可见，侧边栏配置迁移至 v11）：模块目录与模块选择（空=全量）创建导出任务、任务列表 type/status 筛选与分页、任务详情与 report JSON、manifest/data 临时产物地址获取与复制、将导出任务 manifest_key 填入只读恢复 dry-run 并展示校验报告（ok/checksum/migration 兼容/表行/大小/缺失表/字段差异/警告/问题）；按 `ops.backup.read`/`ops.backup.execute` 控制操作；本地 typecheck/build 通过；生产管理员真实页面回归通过（390/1366/3840）。


## 2026-12-21 加固

- 备份/恢复 MCP 动作统一要求 integration:manage（管理员或全局集成 Key），普通 owner:write Key 不可导出/校验全库。
- 导出任务执行结束/异常均清理内存口令；终态失败更新使用独立超时上下文，避免父上下文超时导致任务永久 running；异步 goroutine 增加 panic 兜底。
- 动作日志对 password/secret/signing_key/auth_value/access_token 等字段递归脱敏后落库。

## 2026-12-22 manifest 完整性签名（审计 P1-5 遗留）

- 新增 `ExportManifest.signature_alg`/`signature`（`hmac-sha256`，HMAC-SHA256），导出时由服务端 `crypto.master_key_hex` 派生密钥自动签名；dry-run 在解析 manifest 后优先验签，再执行既有 `data_key`/模块汇总/归档校验和/表数据校验。
- dry-run 报告新增 `signature_verified` 字段；旧无签名 manifest 在未配置密钥时兼容通过（模块初始化与 dry-run 记录告警日志），配置密钥后缺失/错误/篡改签名均返回 `ErrManifestInvalid`。
- 新增单测（`manifest_signature_test.go`）：合法签名导出与 dry-run 通过；篡改 `total_rows`/`data_key`/表 `sha256`/表 `columns`/模块汇总 `sha256`/`created_by`/签名本身/算法均验签失败；缺失签名与旧无签名 manifest 兼容策略；主密钥格式校验。
- 需服务器事项：生产 `.env` 确认已注入 `APP_CRYPTO_MASTER_KEY_HEX`（32 字节十六进制）；启用后历史无签名备份无法直接 dry-run，需重新导出；主密钥轮换时按上文步骤把旧密钥临时放入 `crypto.old_keys` 以支持历史已签名 manifest 验签。

## 2026-12-30 manifest 签名多密钥轮换验签

- dry-run 验签在尝试当前 `crypto.master_key_hex` 派生密钥后，依次尝试 `crypto.old_keys` 各旧主密钥按同一域分离 label 派生的旧签名密钥，任一匹配即通过（`signature_verified=true`），全部不匹配仍返回 `ErrManifestInvalid`；比较使用 `hmac.Equal`。
- 新导出仍只用当前主密钥签名且 manifest 不写入密钥版本；`old_keys` 非法 hex/长度/空值初始化报错（含版本号、不含密钥明文），当前主密钥为空但 `old_keys` 非空时初始化报错。
- 新增单测（`manifest_signature_rotation_test.go`）：旧密钥签名→新 current + old_keys 验签通过；未配置 old_keys 拒绝；篡改后新旧密钥均拒绝；新导出仅当前密钥签名；old_keys 非法格式/空值报错且不泄漏明文；`current 为空 + old_keys` 初始化拒绝及不使用旧密钥验签；原有备份包测试保持通过。
