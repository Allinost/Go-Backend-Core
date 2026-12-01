# V2 → V3 核心/公共数据迁移记录

> 日期：2026-11-30
> 工具：`cmd/v3migrate`（scope=`core` / `public`）
> 前置迁移：业务模块 `goodser / shopchecker / login3rd / ia` 已完成。

## 1. 范围

### core（7 张表）

| 表 | V2 | V3 导入后 | 说明 |
|---|---:|---:|---|
| `users` | 5 | 6 | 保留 V3 `admin`，V2 用户按 username 新增 |
| `roles`（源 `role_models`） | 4 | 4 | 已存在，幂等跳过 |
| `permissions` | 35 | 116 | V2 权限名已全部存在；V3 额外有 food/ops 等权限 |
| `role_permissions` | 32 | 48 | 按 `(role, permission_id)` 补齐缺失映射 |
| `user_roles` | 12（有效 4） | 5 | 按 username 映射；V2 孤儿用户关联跳过 |
| `api_keys` | 5 | 6 | 按 key_hash 幂等，user_id 按 username 重映射 |
| `file_references` | 66 | 66 | 文件引用已迁 |

### public（7 张表）

| 表 | V2 | V3 导入后 | 说明 |
|---|---:|---:|---|
| `zzz_integration_outbox` | 33 | 33 | 全部为 `delivered`，不会重放 |
| `zzz_webhook_configs` | 6 | 6 | Webhook 配置 |
| `zzz_webhook_delivery_logs` | 89 | 89 | 历史投递日志 |
| `zzz_servicenav_type` | 6 | 6 | 服务导航类型 |
| `zzz_servicenav_item` | 10 | 10 | 服务导航条目 |
| `zzz_integration_action_logs` | 2 | 5 | V3 已有更新日志，按 id 幂等跳过 |
| `zzz_integration_connectors` | 0 | 0 | 源库为空 |

## 2. 关键实现

1. **用户/权限/API Key 使用自然键**
   - `users`：按 `username` 幂等，不迁 V2 自增 ID，避免覆盖 V3 `admin`。
   - `permissions`：按 `name` 幂等。
   - `api_keys`：按 `key_hash` 幂等。
   - `user_roles` / `role_permissions`：不迁自增 ID，按唯一约束幂等。
2. **新增迁移 `019_role_permissions_unique.sql`**
   - 为 `role_permissions (role, permission_id)` 增加唯一索引，保证重复导入不产生重复授权。
3. **外盒事件**
   - 源库 33 条全部为 `delivered`，只保留历史，不会触发 V2 事件重放。

## 3. 执行命令

```bash
go run ./cmd/v3migrate plan   -scope core
go run ./cmd/v3migrate dump   -scope core -file backups/core.json
go run ./cmd/v3migrate rehearsal -scope core -file backups/core.json -schema v3_rehearsal_core
go run ./cmd/v3migrate load   -scope core -file backups/core.json
go run ./cmd/v3migrate verify -scope core

go run ./cmd/v3migrate plan   -scope public
go run ./cmd/v3migrate dump   -scope public -file backups/public.json
go run ./cmd/v3migrate rehearsal -scope public -file backups/public.json -schema v3_rehearsal_public
go run ./cmd/v3migrate load   -scope public -file backups/public.json
go run ./cmd/v3migrate verify -scope public
```

两份正式 `/verify` 均通过：

```text
校验通过：allowlist 行数、序列、外键约束、任务工时均正常
```

## 4. PM（developmentManager）说明

**未迁移 V2 PM 业务数据**，原因：

- V3 PM 已由 seed 建立 11 个项目、54 个任务等，是当前权威数据。
- V2 `zzz_development_manager_project_asset` 211 行与 V3 31 行 ID 大量重叠，直接导入会产生重复文档关联。
- V2 `access_point` 9 行全部为 `deleted=1` 的演示数据。
- `db_table` / `db_column` 是 V3 自己的数据字典，不能用 V2 值覆盖。

因此 `pm` scope 保留用于后续按项目/资产人工对账，不参与本次自动迁移。

## 5. 回滚备份

导入前 V3 数据已备份：

- `backups/v3_core_before_load.json`
- `backups/v3_public_before_load.json`
- `backups/v3_all.json`
- `backups/ia_v3_before_load.json`

以上均位于 `.gitignore` 的 `backups/` 下。
