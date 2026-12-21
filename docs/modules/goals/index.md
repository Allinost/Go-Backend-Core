# 理财目标（Goals，WFO-20 / WFO-21）

> 代码：`zzz/goals`
> 宿主：`zzz/asset`（作为资产管理子域挂载，不再注册独立顶层模块）
> 路由：`/api/v1/zzz-asset/goals`（原 `/api/v1/zzz-goals` 已移除）
> 迁移：`migrations/postgres/040_goals.sql`
> 权限：`goals.read`、`goals.create`、`goals.update`、`goals.delete`（editor 默认全量，viewer 仅只读；管理员通配权限可用）
> 目标：在 Go-Core 上实现目标金额/日期、账户份额关联与当前价值计算，以及三情景储蓄投影、进度里程碑和 CSV 导出。

---

## 1. 数据表

### 1.1 `zzz_goal`

| 字段 | 说明 |
|---|---|
| `id` / `name` / `description` / `goal_type` | 目标 ID、名称、描述、类型（默认 `custom`） |
| `subject_id` / `owner_user_id` | 关联财务主体（可选）与目标所属用户 |
| `target_amount` / `target_date` | 目标金额与目标日期（`YYYY-MM-DD`） |
| `currency` | 目标币种；当前估值口径统一为 `CNY`，仅支持 CNY |
| `monthly_contribution` | 计划每月储蓄投入 |
| `conservative_return` / `base_return` / `optimistic_return` | 保守/基准/乐观情景年化收益率，需满足 `保守 <= 基准 <= 乐观`，范围 -0.5 到 1 |
| `status` | `active` / `paused` / `archived` |
| `note` / `created_by` / `updated_by` | 备注与审计字段 |
| `deleted` / `deleted_at` | 软删除标记 |

### 1.2 `zzz_goal_account_share`

| 字段 | 说明 |
|---|---|
| `goal_id` | 目标 ID，级联删除 |
| `account_kind` | `asset`（资产账户）或 `ia`（投资分析账户） |
| `account_id` | 资产账户为数字 ID 字符串，投资分析账户为 UUID |
| `share_percent` | 计入目标的账户价值百分比，范围 0–100，保留 4 位小数 |

- 唯一索引：`(goal_id, account_kind, account_id)`。
- 同一账户在所有未删除目标上的份额合计不得超过 100%。

---

## 2. API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/zzz-asset/goals?page=&page_size=&subject_id=&status=&keyword=` | `goals.read` | 分页列表；返回 `items/total/has_more/page/page_size/summary`，`summary` 含目标数、active 数、已达成数、目标总额、当前总额与整体进度 |
| POST | `/api/v1/zzz-asset/goals` | `goals.create` | 创建目标；三情景默认：base=0.05，conservative=base-0.02，optimistic=base+0.03 |
| GET | `/api/v1/zzz-asset/goals/:id` | `goals.read` | 目标详情，含账户份额、估值明细、当前价值、进度、剩余金额/月数 |
| PUT | `/api/v1/zzz-asset/goals/:id` | `goals.update` | 部分更新目标字段 |
| DELETE | `/api/v1/zzz-asset/goals/:id` | `goals.delete` | 软删除目标 |
| GET | `/api/v1/zzz-asset/goals/:id/shares` | `goals.read` | 返回 `items`（账户份额）、`breakdown`（逐账户估值）、`current_value`、`warnings` |
| PUT | `/api/v1/zzz-asset/goals/:id/shares` | `goals.update` | 全量替换账户份额；请求体 `{items:[{account_kind, account_id, share_percent}]}` |
| GET | `/api/v1/zzz-asset/goals/:id/projection?as_of=&months=` | `goals.read` | 储蓄投影：三情景终值/缺口/是否达标/达标日期、所需每月投入、25/50/75/100% 里程碑、月度三情景曲线；`months` 可覆盖默认到目标日期的月数（上限 600） |
| GET | `/api/v1/zzz-asset/goals/:id/export.csv?as_of=&months=` | `goals.read` | 导出三情景月度投影 CSV |

### 2.1 创建/更新请求字段

`CreateGoalReq`：`subject_id`、`name`（必填）、`description`、`goal_type`、`target_amount`（必填，>0）、`target_date`（必填，`YYYY-MM-DD`）、`currency`、`monthly_contribution`、`conservative_return`、`base_return`、`optimistic_return`、`status`、`note`。

`UpdateGoalReq` 同名字段均为可选指针；`subject_id` 传 `0` 可清空关联主体。

### 2.2 访问控制

- 管理员（RBAC 管理员/通配权限）可访问全部目标。
- 非管理员仅可访问：`owner_user_id` 等于当前用户的目标，或关联 `subject_id` 财务主体（主体所有者或主体成员）。
- 创建/更新目标时绑定 `subject_id` 需主体存在且当前用户可访问。
- 替换账户份额时校验资产账户 `zzz_asset_account.subject_id` / IA 账户 `zzz_ia_accounts.subject_id` 所属财务主体对当前调用者可访问（无主体历史账户保持兼容），无权绑定返回 `goal_forbidden`；跨目标份额合计在事务内锁定目标与关联账户后复核，超过 100% 返回 `share_exceeded`，错误信息不返回其他目标的份额合计。
- 目标列表通过批量读取份额、资产汇率、IA 汇率、账户基础信息与 IA 币种价值避免逐目标 N+1 查询，同时保持分页前全量汇总口径不变。

---

## 3. 当前价值计算（WFO-20）

目标详情与份额接口会实时计算：

- **资产账户（`asset`）**：账户 `balance` 按资产模块最新汇率表 `zzz_asset_fx_rate` 折算为 CNY（CNY=1）；缺少汇率时告警并跳过该账户估值（`missing_rate=true`）。账户份额分配值 = 账户 CNY 价值 × `share_percent / 100`。
- **投资分析账户（`ia`）**：按账户聚合 `zzz_ia_positions` 中 `status='holding'` 的持仓价值（`last_price` 为空/<=0 时回退 `avg_cost`），加上 `zzz_ia_cash_flows` 的现金净额（`deposit/transfer_in` 为正，其余为负），原币金额按 `zzz_ia_fx_rates` 最新汇率折算为 CNY（兼容 `CNY->ccy` 与 `ccy->CNY` 键）；缺汇率时告警并跳过该币种。
- 目标当前价值 = 各份额分配值之和（round4）；进度 = 当前价值 / 目标金额 × 100（round2）；剩余金额 = `max(0, target - current)`。
- 关联账户被删除后不会导致接口报错，会在 `share_breakdown`/`warnings` 中标记并跳过估值。

---

## 4. 储蓄投影（WFO-21）

### 4.1 公式

- 月收益率：`m = (1 + r)^(1/12) - 1`
- 月末定投终值：`FV(n) = PV × (1+m)^n + PMT × ((1+m)^n - 1) / m`（`m ≈ 0` 时退化为 `PV + PMT×n`）
- 达到目标所需每月投入（基准收益率）：`PMT = (Target - PV × (1+m)^n) × m / ((1+m)^n - 1)`，不足 0 时返回 0
- 默认投影月数 `n` 为估值日到 `target_date` 的月数；可通过 `months` 查询参数覆盖（上限 600 个月，超出截断并告警）。目标日期早于估值日时默认 `n=0` 并告警。

### 4.2 响应内容

- `scenarios`：固定顺序 `conservative`、`base`、`optimistic`，包含年化收益率、月收益率、终值 `future_value`、相对目标缺口 `gap`、`on_track`、达成目标月份日期 `target_reached_date`。
- `required_monthly_contribution`：基准收益率下达到目标所需每月投入。
- `milestones`：25% / 50% / 75% / 100% 四个里程碑；`achieved` 表示当前价值是否已达到，未达到时按基准情景计算 `projected_date` 与 `months_from_now`。
- `curve`：从第 0 月到第 `horizon_months` 月的每个投影点，含日期与三情景价值。
- `warnings`：继承目标估值告警（如缺少汇率、关联账户缺失），并包含目标日期已过或投影截断等提示。

### 4.3 CSV 导出

`GET /api/v1/zzz-asset/goals/:id/export.csv` 返回 UTF-8 CSV，列：

`month,date,conservative_value,base_value,optimistic_value,target_amount,base_progress_percent`

每个投影月一行（第 0 行含当前价值），`month=0` 对应当前基线，其余行对应月度投影点。

---

## 5. 测试状态

- 单元测试（`zzz/goals/goals_test.go`）：目标字段校验与默认值、零收益情景与里程碑/CSV、复利与所需月投、三情景单调性与曲线一致、RBAC 权限播种（保留其他模块权限，viewer 仅只读，editor 全部权限）全部通过；`go build ./...` 与 `go test -short ./zzz/goals` 通过。
- PG 测试（`zzz/goals/goals_pg_test.go`）：`TestGoalsCRUDValuationProjectionPostgres` 覆盖主体与成员访问范围、资产/投资账户估值与跨目标份额上限、目标更新列表汇总、投影与 CSV、软删除、份额查询；2026-12-17 开发库应用迁移 040 后执行通过（完整 `./zzz/goals` PG 包 57.8s；修正测试中 raw SQL 占位符为 `$1`）。本地真实页面回归 `/modules/zzz/goals`（390/1366/3840）通过；生产待部署验收。
- 2026-12-21 安全与批量优化 PG 测试（`zzz/goals/goals_security_pg_test.go`）：`TestGoalsShareAccessLeakAndConcurrencyPostgres` 覆盖绑定资产/IA 账户主体鉴权、跨目标超配错误不泄露他目标合计、并发替换同一账户份额事务锁复核；`TestGoalsListBatchViewMatchesDetailPostgres` 覆盖批量列表估值与单目标明细一致、缺失/已删除账户告警与汇总口径；带 `TEST_DATABASE_URL` 执行通过。
- 生产（2026-12-17 验收通过）：数据库 applied=44，`/zzz-asset/goals` 200；使用 `UATPROD-20261217-1282` 目标完成创建→绑定资产账户 10% 份额→三情景投影→CSV 导出→删除，清理残留 0；管理员/ viewer 生产页面回归通过（viewer 无 `goals.create` 等写权限且写接口 403）。
- 前端页面（WFO-22，本地实现）：`Go-Frontend-Core` `c823df7` 新增「理财目标」页面（路由 `/modules/zzz/goals`，侧边栏默认配置迁移至 v5）：目标列表汇总/状态与关键词筛选/分页、新建/编辑/删除、详情（份额估值与账户份额编辑）、三情景投影（所需月投、里程碑、SVG 曲线与月度表、`as_of/months` 参数）、CSV 导出；本地 `npm run typecheck`、`npm run build`（13.61s，1571 modules）通过；真实页面联调与权限显隐验收待网络恢复后执行。
