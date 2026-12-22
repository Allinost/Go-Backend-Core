# 财务健康中心（financehealth）

> 代码：`zzz/financehealth`
> 宿主：`zzz/asset`（作为资产管理子域挂载，不再注册独立顶层模块）
> 路由：`/api/v1/zzz-asset/financehealth`（原 `/api/v1/financehealth` 已移除）
> 迁移：`migrations/postgres/032_finance_health.sql`、`migrations/postgres/049_finance_health_dismissal_scope.sql`
> 权限：`finance.health.read`、`finance.health.update`
> 定位：跨资产复式账、投资分析、保险、美食储值桥接、调度与认证的可扩展健康检查与安全修复中心。

---

## 1. 能力范围

- 统一 `Finding` 模型：严重级别（`critical/error/warning/info`）、分类、实体类型/ID、消息、明细、可跳转路径、自动修复动作、`data_hash` 与忽略信息。
- 可扩展检查器注册机制：实现 `Checker` 接口后通过 `Service.RegisterChecker` 注册，`Code` 必须唯一；内置检查器随模块初始化自动注册。
- 忽略项持久化：按 `finding_key + data_hash + scope_key` 绑定，数据变化后 `data_hash` 变化，旧忽略自动失效并让 finding 重新出现；管理员忽略写入 `global`，普通用户忽略写入 `user:<id>`，互不影响。
- 安全自动修复：当前支持汇率类 finding 的 `fetch_fx`（调用 `zzz-asset` 的公开汇率同步，幂等），修复结果写入 `zzz_finance_health_fix_log`。
- 权限与主体隔离：读取/写操作分别受 `finance.health.read`、`finance.health.update` 控制；非管理员仅能查看自己拥有或作为成员的主体下 finding，调度/API Key 等管理员专属检查项不会返回。
- 前端契约：`GET /findings` 直接运行检查并返回当前 finding、汇总与分类列表，前端无需分步 "run → fetch"。

---

## 2. API

前缀：`/api/v1/zzz-asset/financehealth`

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/findings?category=` | `finance.health.read` | 运行全部或指定分类检查，返回 finding、汇总、分类、耗时 |
| POST | `/run` | `finance.health.update` | 同上，主动触发；body 可选 `{ "category": "ledger" }` |
| GET | `/dismissals` | `finance.health.read` | 列出忽略项；管理员只返回 `global` 记录，非管理员返回 `global` + 自己的 `user:<id>` 记录，并仅保留当前可见 finding 对应的项 |
| POST | `/findings/dismiss` | `finance.health.update` | 忽略 finding；body `{ "key", "data_hash", "note" }` |
| POST | `/findings/fix` | `finance.health.update` | 执行安全自动修复；body `{ "key", "data_hash", "action": "fetch_fx" }` |

响应示例（`GET /findings`）：

```json
{
  "checked_at": "2026-12-16T08:30:00Z",
  "duration_ms": 18,
  "categories": ["ledger", "accounts", "fx", "investments", "food", "insurance", "retirement", "wellness", "goals", "rebalance", "budget", "scheduler", "auth"],
  "findings": [
    {
      "id": "0f2c...",
      "key": "fx.missing_fx:currency:CHF",
      "code": "fx.missing_fx",
      "severity": "error",
      "category": "fx",
      "entity_type": "currency",
      "entity_id": "CHF",
      "message": "缺少 CHF 汇率",
      "detail": "存在 CHF 币种账户或条目，但汇率表中没有该币种记录",
      "fix_action": { "id": "fetch_fx", "label": "同步汇率", "params": { "currency": "CHF" } },
      "navigate_to": "/asset",
      "data_hash": "…64位sha256…",
      "dismissed": false
    }
  ],
  "summary": {
    "critical": 0,
    "error": 1,
    "warning": 0,
    "info": 0,
    "total": 1,
    "open": 1,
    "dismissed": 0
  }
}
```

### 2.1 Summary 口径

- `total = open + dismissed`。
- `critical/error/warning/info` 仅统计**未忽略（open）** finding，忽略后对应严重级别计数下降。
- `summary.dismissed` 为当前数据下仍匹配忽略记录的 finding 数；数据变化导致 hash 变更后不再计为 dismissed，finding 重新计入 open。

### 2.2 忽略与修复校验

- `dismiss` / `fix` 会先按当前数据重新检查；仅当 `key + data_hash` 与当前 finding 一致时才执行，数据已变化或伪造 hash 返回不存在语义错误。
- `dismiss` 的忽略作用域：管理员（`All`）写入 `global`，普通用户写入 `user:<uid>`。`findings`/`run` 与 `dismissals` 对普通用户只加载 `global` + 自己的 `user:<uid>` 记录，管理员只加载 `global`；用户 A 的个人忽略不影响用户 B 与管理员。
- 修复动作必须与 finding 自带的 `fix_action.id` 完全匹配，不支持的动作为参数错误；修复执行失败时仍写审计日志并返回 `status=failed` 与失败原因。

---

## 3. 内置检查项

| 检查器 Code | 分类 | 严重级别 | 说明 |
|---|---|---|---|
| `ledger.journal_incomplete` | `ledger` | `error` | 已过账凭证分录少于 2 条 |
| `ledger.journal_imbalance` | `ledger` | `critical` | 同币种 `SUM(amount)<>0` 或跨币种 `SUM(amount_cny)<>0` |
| `accounts.balance_mismatch` | `accounts` | `error` | 账户 `balance` 与已过账分录 `SUM(amount)` 不一致（容差 0.0001） |
| `accounts.duplicate_external_id` | `accounts` | `warning` | 非手工流水相同 `source + external_id` 重复 |
| `fx.missing_fx` / `fx.stale_fx` | `fx` | `error` / `warning` | 非 CNY 账户/条目币种无汇率，或最新汇率距当前超过 36 小时（与资产模块汇率新鲜度口径一致）；附带 `fetch_fx` 修复动作 |
| `investments.ia_negative_position` | `investments` | `error` | IA 持仓 `shares/available_shares/locked_shares` 为负 |
| `investments.ia_position_mismatch` | `investments` | `error` | IA 持仓份额与已确认流水重放合计不一致 |
| `food.bridge_mismatch` | `food` | `warning` | 资产条目与关联美食储值卡余额不一致，或卡片已删除 |
| `food.stored_value_expiring` | `food` | `warning` | 余额 > 0 且在 30 天内到期或已过期的 active 储值卡（只读提示，跳转 `/food?tab=stored`，不自动改余额/状态） |
| `food.offer_expired_active` | `food` | `warning` | 已过 `valid_to` 但仍为 active 的优惠（只读提示，跳转 `/food?tab=offers`，不自动改状态） |
| `insurance.overdue_premium` | `insurance` | `warning` | 待缴保费 `due_date < CURRENT_DATE` |
| `retirement.plan_incomplete` | `retirement` | `error`/`warning` | 退休方案缺阶段（error）或缺转轨/完全退休日期（warning） |
| `retirement.account_missing` | `retirement` | `error` | 退休方案关联资产/IA 账户不存在或已删除 |
| `retirement.share_exceeded` | `retirement` | `error` | 账户在退休方案与 Goals 中份额合计超过 100% |
| `retirement.benefit_unconfirmed` | `retirement` | `warning` | 延迟福利领取日期/年龄缺失、企业年金归属日期缺失或 data_quality 未核实 |
| `retirement.premium_duplicate_risk` | `retirement` | `warning` | 月支出声明已含保费但仍存在保险缴费事件，存在重复计入风险 |
| `retirement.high_swr` | `retirement` | `warning` | SWR>4% 且预计退休期超过 40 年 |
| `retirement.spending_baseline_stale` | `retirement` | `warning` | 绑定主体的账本近 12 个月已过账支出覆盖 <6 个月或最新支出月份早于上月 |
| `retirement.latest_run` | `retirement` | `error`/`warning`/`info` | 最新模拟快照压力情景耗尽、风险门禁未通过、快照落后于方案更新或落后于关联财富/保险/账本/IA 源数据更新（`retirement.simulation_source_stale`） |
| `wellness.profile_incomplete` | `wellness` | `warning` | 健康档案缺医疗/长期照护预算或缺启用的健康寿命情景（只读建议，跳转 `/wellness`，前端映射至独立模块 `/modules/zzz/wellness`） |
| `wellness.budget_unconfirmed` | `wellness` | `warning` | 最新健康预算 `data_quality` 非 `user_confirmed`，或医疗/长期照护月预算均为 0 |
| `wellness.insurance_coverage_gap` | `wellness` | `warning` | 有正健康预算且绑定主体的档案缺少有效 CNY 保险保障记录（仅规划参考，不代表理赔/临床结论，不自动改保单） |
| `goals.target_overdue` | `goals` | `warning` | 活跃理财目标已过 `target_date`（按 owner/主体成员隔离，只读提醒，跳转 `/asset?tab=goals`） |
| `goals.no_account_shares` | `goals` | `warning` | 活跃理财目标未关联任何正份额 `zzz_goal_account_share`，无法计算当前价值/进度（只读提醒） |
| `rebalance.target_weight_invalid` | `rebalance` | `warning` | 活跃再平衡模型未配置目标或目标权重合计偏离 100% 超过 0.01（按 owner/主体成员隔离，只读提醒，跳转 `/asset?tab=rebalance`） |
| `budget.group_exceeded` | `budget` | `warning` | 活跃预算组当前月支出超出有效预算（含单月覆盖与 rollover 结转，按资产模块预算计划口径计算；按主体隔离，只读提醒，不自动修改预算/流水，跳转 `/asset?tab=budget`） |
| `scheduler.last_run_failed` | `scheduler` | `error` | 活跃调度任务最近一次日志为 failed 且发生在 24 小时内（仅管理员） |
| `auth.api_key_expired` | `auth` | `error` | 活跃 API Key 已过期（仅管理员） |
| `auth.api_key_expiring` | `auth` | `warning` | 活跃 API Key 将在 7 天内过期（仅管理员） |

说明：当前 `fx`、`accounts.duplicate_external_id`、`food.bridge_mismatch` 属于全局检查项；其余与账务/投资/保险相关的检查项按财务主体归属过滤。后续可继续为全局检查项补充主体归属字段。

2026-12-21 新增 `food.stored_value_expiring`：查询 `zzz_food_stored_value` 中 `deleted=false/status=active/balance>0/expire_at <= CURRENT_DATE+30` 的卡片，返回剩余天数（已过期/今天到期/N 天后到期）与余额，只读提示不写业务数据；前端 FinanceHealth 跳转映射补充 `/food?tab=stored`，美食储值卡卡片同步显示临期/过期标签。

同日新增 `goals` 分类只读检查：`goals.target_overdue`（活跃目标 `target_date < CURRENT_DATE`）与 `goals.no_account_shares`（活跃目标无任何正份额账户份额），均按 owner + 主体成员隔离、仅提醒不自动改目标；前端 FinanceHealth 增加「理财目标」分类标签与 `/asset?tab=goals` 跳转映射。

新增 `rebalance` 分类只读检查 `rebalance.target_weight_invalid`：活跃再平衡模型无目标或目标权重合计与 100% 偏差 >0.01 时提示，按 owner + 主体成员隔离、不自动改目标；前端 FinanceHealth 增加「资产再平衡」分类标签与 `/asset?tab=rebalance` 跳转映射。

---

## 4. 数据结构（迁移 032 + 049）

`zzz_finance_health_dismissal`

| 字段 | 说明 |
|---|---|
| `finding_key` + `data_hash` + `scope_key` | 唯一索引；绑定具体 finding、数据快照与忽略作用域（`global` / `user:<id>`） |
| `scope_key` | 迁移 049 新增，默认 `global`；历史忽略记录回填为 `global` |
| `code` / `entity_type` / `entity_id` | 忽略时的 finding 定位信息 |
| `note` | 忽略备注 |
| `dismissed_by` | 操作人 |
| `created_at` / `updated_at` | 创建/更新时间 |

`zzz_finance_health_fix_log`

| 字段 | 说明 |
|---|---|
| `finding_key` / `data_hash` | 修复对应的 finding |
| `action` | 动作 ID，如 `fetch_fx` |
| `status` | `success` / `failed` |
| `message` | 修复结果或错误信息 |
| `operator` | 操作人 |
| `created_at` | 执行时间 |

---

## 5. 权限播种

`SeedPermissions` 幂等创建：

- `finance.health.read`：「查看财务健康检查与 finding」
- `finance.health.update`：「执行检查、忽略 finding 与安全自动修复」

并为既有角色补齐：`viewer` 仅获得 `read`，`editor` 获得 `read + update`，保留其他模块已授予的自定义权限。

---

## 6. 校验状态（2026-12-16）

- 已完成并通过：`go build ./...`、`go test -short ./zzz/financehealth ./zzz/asset ./cmd/server`（含检查器注册、hash 变化、汇总口径、权限播种单测）。
- 已通过（2026-12-16 网络恢复后复测）：`go test -count=1 -p 1 -timeout 900s ./zzz/financehealth`（59.5s），`TestFinanceHealthCheckersPostgres` 覆盖全部内置检查项、分类过滤、主体隔离、忽略失效、修复动作校验与日志。
- 生产验收（2026-12-17）：生产已部署最新版，`GET /financehealth/findings` 返回 200（8 分类、当前 findings=0）；完整 PG 包 62.2s 通过；管理员生产页面（财务健康/立即检查入口）与 viewer 页面（无立即检查/忽略/修复按钮）回归通过，390/1366/3840 无错误；因生产无 open finding，未执行生产 dismiss/fix 写操作（PG 已覆盖）。
- 退休分类补充（2026-12-18）：新增 `CategoryRetirement = "retirement"` 与 `zzz/financehealth/retirement_checks.go`；`TestFinanceHealthRetirementCheckersPostgres`（开发库临时 schema 全量迁移，62.7s；后续补充检查后 58.8s 复测通过）覆盖 plan_incomplete / premium_duplicate_risk / high_swr / benefit_unconfirmed / account_missing / share_exceeded / stress_depleted / risk_gate_failed / simulation_stale / **spending_baseline_stale** / **simulation_source_stale** 及非管理员 owner/主体过滤；`go test -short ./...`、`go vet ./...` 通过。退休检查器只读给出 finding，不自动修改财务假设。
- wellness 跨模块检查（M3，2026-12-21 本机实现）：新增 `CategoryWellness = "wellness"` 与 `zzz/financehealth/wellness_checks.go`（`wellness.profile_incomplete` / `wellness.budget_unconfirmed` / `wellness.insurance_coverage_gap`，按 owner+主体成员隔离、只读不自动修改保单/方案）；单测 `wellness_checks_test.go` 与 `go build`/`go vet`/`go test -short ./zzz/financehealth ./zzz/wellness` 通过；PG 用例 `TestFinanceHealthWellnessCheckersPostgres` 已编写，待家庭服务器网络/DB 恢复后执行。2026-12-22 个人健康独立为业务模块后，3 个 wellness finding 的 `navigate_to` 统一改为 `/wellness`，前端映射到 `/modules/zzz/wellness`。
- 前端页面（WFO-05，本地实现）：`Go-Frontend-Core` `971c02e` 新增「财务健康」页面（路由 `/modules/zzz/financehealth`，侧边栏配置迁移至 v7）与仪表盘健康摘要卡片：汇总/严重级别计数、分类与级别筛选、显示已忽略、findings 列表（问题/实体/详情/忽略信息/跳转）、立即检查、忽略备注弹窗、自动修复按钮（按 `finance.health.update` 显隐）、忽略记录列表；仪表盘卡片按 `finance.health.read` 显隐；后续修复后端旧短路径 `navigate_to`（`/asset`、`/ia` 等）到前端模块路由的映射，并在路由层添加 `/asset`、`/ia`、`/zzz-asset/financehealth`、`/goals`、`/wealth`、`/rebalance` 兼容重定向；本地 typecheck/build 通过；生产真实页面回归通过。
- 忽略作用域与只读预算检查（2026-12-22 本机实现）：新增迁移 `049_finance_health_dismissal_scope.sql`（`scope_key` 默认/回填 `global`，唯一索引调整为 `finding_key + data_hash + scope_key`，可重复执行）；管理员忽略写 `global`、普通用户写 `user:<uid>`，`Run`/`ListDismissals` 按作用域加载；新增 `budget.group_exceeded`（`budget` 分类，只读提示，按主体隔离，支出/覆盖/结转口径与资产预算计划一致）并将 `fx.stale_fx` 统一为资产模块 36 小时新鲜度口径；`go test -short -count=1 -p 1 ./zzz/financehealth`、带 `TEST_DATABASE_URL` 的 `go test -count=1 -p 1 ./zzz/financehealth` 与 `go build ./...` 通过。
