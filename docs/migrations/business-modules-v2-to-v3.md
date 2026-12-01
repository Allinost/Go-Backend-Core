# V2 → V3 业务模块数据迁移 Runbook

> 适用范围：`goodser`、`shopchecker`、`login3rd`、`ia` 四个已迁入 PostgreSQL 的业务模块。
> 工具：`cmd/v3migrate`；Schema：`migrations/postgres/008`–`018`。
> 说明：V3 代码、表结构、模块注册和鉴权已完成；本 Runbook 只描述旧数据导入。

---

## 1. 前置条件

1. V3 PostgreSQL 已应用全部迁移：

   ```bash
   curl -s http://127.0.0.1:29090/api/v1/migrate/schema/migrations
   # 期望 total=18 applied=18 pending=0
   ```

2. `.env` 同时配置 V3 PG 与 V2 MySQL：

   ```env
   # V3 目标库
   APP_DATABASE_POSTGRES_MAIN_HOST=...
   APP_DATABASE_POSTGRES_MAIN_PORT=5432
   APP_DATABASE_POSTGRES_MAIN_USER=...
   APP_DATABASE_POSTGRES_MAIN_PASSWORD=...
   APP_DATABASE_POSTGRES_MAIN_DBNAME=...

   # V2 源库（仅供 v3migrate 使用，V3 运行时不连接）
   APP_DATABASE_MYSQL_MAIN_HOST=<V2_MYSQL_HOST>
   APP_DATABASE_MYSQL_MAIN_PORT=<V2_MYSQL_PORT>
   APP_DATABASE_MYSQL_MAIN_USER=...
   APP_DATABASE_MYSQL_MAIN_PASSWORD=...
   APP_DATABASE_MYSQL_MAIN_DBNAME=...
   ```

   `APP_DATABASE_MYSQL_MAIN_ENABLED` 可保持 `false`，`v3migrate` 直接按上面的连接信息建临时连接。

3. V2 表已完成 `zzz_` 前缀迁移：
   - `login3rd` 源表应为 `zzz_login3rd_platforms` / `zzz_login3rd_accounts`。
   - 其余模块源表名与 V3 一致。

4. 迁移窗口内冻结 V2 对应模块写入，避免 dump 期间数据漂移。

---

## 2. 模块范围

| scope | 表数 | 主要表 |
|---|---:|---|
| `goodser` | 19 | 库存目录、商品、入库/出库、捆/组合包、序列号等 |
| `shopchecker` | 3 | `zzz_shopchecker_products` / `price_records` / `notification_logs` |
| `login3rd` | 2 | `zzz_login3rd_platforms` / `zzz_login3rd_accounts` |
| `ia` | 13 | 账户、标的、交易、持仓、流水、定投、告警等 |

> 不传 `-scope` 时默认 `all`，会同时迁移基座/公共/PM 等 allowlist 表；业务模块建议按 scope 分批执行。

---

## 3. 迁移步骤（每个模块重复）

以下以 `shopchecker` 为例，其他模块替换 `-scope` 即可。

### 3.1 检查行数

```bash
go run ./cmd/v3migrate plan -scope shopchecker
```

- 输出每张表的 `v2_rows` / `v3_rows`。
- 首次执行时 V3 行数应为 0。
- 如果源表显示 `(V2 不存在)`，先核对源库表名和 `APP_DATABASE_MYSQL_MAIN_DBNAME`。

### 3.2 导出

```bash
go run ./cmd/v3migrate dump -scope shopchecker -file backups/shopchecker.json
```

- `backups/` 已加入 `.gitignore`，不要提交。
- 默认按 `Asia/Shanghai` 解释 MySQL `DATETIME`；若 V2 实际存 UTC：

  ```bash
  go run ./cmd/v3migrate dump -scope shopchecker -file backups/shopchecker.json -source-tz UTC
  ```

### 3.3 演练（推荐）

```bash
go run ./cmd/v3migrate rehearsal \
  -scope shopchecker \
  -file backups/shopchecker.json \
  -schema v3_rehearsal_shopchecker
```

- 在独立 `v3_rehearsal*` schema 中建表、导入、校验，不影响正式 V3。
- 每次会重建 schema，可反复执行；加 `-keep` 可保留供人工核对。
- 通过后再执行正式导入。

### 3.4 正式导入

```bash
go run ./cmd/v3migrate load -scope shopchecker -file backups/shopchecker.json
go run ./cmd/v3migrate verify -scope shopchecker
```

- `load` 按依赖顺序插入，使用 `ON CONFLICT DO NOTHING`；重复执行不会产生重复行，但也不会覆盖已存在行。
- 显式 ID 写入后会自动重置 identity 序列。
- `verify` 检查行数、序列、未验证外键以及模块业务不变量。
- V3 启动后由 seed 新增的表（如 `login3rd` 平台、PM 台账、Goodser 默认系列）允许目标行数多于源表。

### 3.5 其余模块命令

```bash
# login3rd
go run ./cmd/v3migrate plan   -scope login3rd
go run ./cmd/v3migrate dump   -scope login3rd -file backups/login3rd.json
go run ./cmd/v3migrate rehearsal -scope login3rd -file backups/login3rd.json -schema v3_rehearsal_login3rd
go run ./cmd/v3migrate load   -scope login3rd -file backups/login3rd.json
go run ./cmd/v3migrate verify -scope login3rd

# ia
go run ./cmd/v3migrate plan   -scope ia
go run ./cmd/v3migrate dump   -scope ia -file backups/ia.json
go run ./cmd/v3migrate rehearsal -scope ia -file backups/ia.json -schema v3_rehearsal_ia
go run ./cmd/v3migrate load   -scope ia -file backups/ia.json
go run ./cmd/v3migrate verify -scope ia

# goodser
go run ./cmd/v3migrate plan   -scope goodser
go run ./cmd/v3migrate dump   -scope goodser -file backups/goodser.json
go run ./cmd/v3migrate rehearsal -scope goodser -file backups/goodser.json -schema v3_rehearsal_goodser
go run ./cmd/v3migrate load   -scope goodser -file backups/goodser.json
go run ./cmd/v3migrate verify -scope goodser
```

Goodser 的额外业务校验见 [goodser-v2-to-v3.md](goodser-v2-to-v3.md)。

---

## 4. 导入后检查

1. 行数与序列：

   ```bash
   go run ./cmd/v3migrate verify -scope <scope>
   ```

2. 服务健康：

   ```bash
   curl -s http://127.0.0.1:29090/api/v1/health/modules
   ```

3. 业务抽检：
   - `shopchecker`：`GET /api/v1/shopchecker/products`
   - `login3rd`：`GET /api/v1/login3rd/platforms`
   - `ia`：`GET /api/v1/zzz-ia/accounts`
   - `goodser`：`GET /api/v1/zzz-goodser/inventories`

   以上接口除远程浏览器 token 页面外均要求登录；使用 `Authorization: Bearer <Token>`。

---

## 5. 回滚与保留

- 迁移窗口内保留 V2 MySQL 只读快照。
- `load` 不删除、不覆盖已有行；失败修复后可重复执行。
- 正式上线后 V2 模块冻结但数据保留；确认 V3 稳定后再评估下线。
- 不把 `backups/*.json`、数据库密码提交到 Git。

---

## 6. 执行记录

| 日期 | scope | 结果 |
|---|---|---|
| 2026-11-30 | `shopchecker` | 222 行，verify 通过 |
| 2026-11-30 | `login3rd` | 13 行，verify 通过 |
| 2026-11-30 | `ia` | 18 行，verify 通过（导入前清理 V3 烟测数据） |
| 2026-11-30 | `goodser` | 181 行 + 默认系列，verify 通过 |

> V3 业务模块数据已就绪；核心/公共数据迁移记录见 [core-public-v2-to-v3.md](core-public-v2-to-v3.md)。
