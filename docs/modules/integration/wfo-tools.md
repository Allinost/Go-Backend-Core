# MCP / OpenClaw 财务域新工具与审计（WFO-31）

> 代码：各模块 `integration_actions.go`；注册入口：`modules.Get("integration").Actions()`
> 网关：`internal/modules/integration`（API Key / JWT 作用域校验、写操作幂等、动作审计日志）
> 说明：本任务不新增数据库迁移；新增动作自动复用现有集成动作审计（`PostgresActionLogger`）与 MCP `tools/list`/`tools/call` 暴露机制。

---

## 1. 权限作用域约定

- 只读动作：`owner:read`
- 写动作：`owner:write`，并标记 `Mutating=true`（MCP 工具声明 destructive/非只读；带 `request_id` 时启用幂等）
- OpenClaw API Key 需具备对应作用域；调用记录写入集成动作日志（动作名、调用者、AuthMethod、API Key ID、请求参数摘要、结果/错误、耗时）。

---

## 2. 新增动作清单

### 2.1 财务健康中心（`zzz/financehealth`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `finance.health.findings` | owner:read | 否 | 执行健康检查并返回 findings/汇总，参数 `{category?}` |
| `finance.health.dismissals` | owner:read | 否 | 列出已忽略 finding |
| `finance.health.dismiss` | owner:write | 是 | 忽略 finding，参数 `{key, data_hash, note?}` |
| `finance.health.fix` | owner:write | 是 | 执行安全自动修复，参数 `{key, data_hash, action}` |

### 2.2 理财目标（`zzz/goals`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `goals.list` | owner:read | 否 | 目标列表与账户份额估值汇总 |
| `goals.get` | owner:read | 否 | 目标详情，参数 `{id}` |
| `goals.projection` | owner:read | 否 | 三情景投影，参数 `{id, as_of?, months?}` |
| `goals.create` | owner:write | 是 | 创建目标 |
| `goals.update` | owner:write | 是 | 更新目标，参数 `{id, ...UpdateGoalReq}` |
| `goals.shares.replace` | owner:write | 是 | 全量替换账户份额，参数 `{id, items}` |
| `goals.delete` | owner:write | 是 | 软删除目标，参数 `{id}` |

### 2.3 统一财富总览（`zzz/wealth`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `wealth.overview` | owner:read | 否 | 统一财富总览，参数 `{subject_id?}`；含去重对账与 dataquality 指标 |

### 2.4 资产配置再平衡（`zzz/rebalance`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `rebalance.profiles.list` | owner:read | 否 | 配置模型列表 |
| `rebalance.profile.get` | owner:read | 否 | 配置模型详情，参数 `{id}` |
| `rebalance.profile.create` | owner:write | 是 | 创建配置模型 |
| `rebalance.profile.update` | owner:write | 是 | 更新配置模型，参数 `{id, ...UpdateProfileReq}` |
| `rebalance.targets.replace` | owner:write | 是 | 替换目标权重，参数 `{id, items}` |
| `rebalance.worksheet` | owner:read | 否 | 计算工作表，参数 `{id, as_of?}` |
| `rebalance.draft.create` | owner:write | 是 | 保存工作表草案，参数 `{id, name, as_of?}` |
| `rebalance.drafts.list` | owner:read | 否 | 草案列表，参数 `{id}` |

### 2.5 可观测性（`zzz/observability`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `observability.status` | owner:read | 否 | 统一可观测性状态快照（财务健康/调度/备份/导入待复核/告警统计） |
| `observability.alerts.scan` | integration:manage | 是 | 扫描 critical/error findings 与近 24h 失败备份任务并发送 Webhook（12h 冷却去重）；仅管理员/全局集成 Key 可调用 |

### 2.6 备份与恢复演练（`internal/modules/backup`）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `backup.modules.list` | integration:manage | 否 | 可备份模块与表清单（仅管理员/全局集成 Key） |
| `backup.jobs.list` | integration:manage | 否 | 任务列表，参数 `{type?, status?, page?, page_size?}` |
| `backup.job.get` | integration:manage | 否 | 任务详情，参数 `{id}` |
| `backup.export.create` | integration:manage | 是 | 创建模块化导出任务，参数 `{modules?, password?}`；`password` ≥8 字符启用 scrypt+AES-256-GCM 加密，仅内存传递 |
| `backup.restore.dry_run` | integration:manage | 是 | 只读恢复 dry-run 校验，参数 `{manifest_key, password?}`；加密备份必须提供导出时口令 |

### 2.7 个人健康管理（`zzz/wellness`，2026-12-21 同步）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `wellness.profiles.list` | owner:read | 否 | 健康档案列表，参数 `{page?, page_size?, subject_id?, keyword?}` |
| `wellness.profile.get` | owner:read | 否 | 档案详情，参数 `{id}` |
| `wellness.profile.create` | owner:write | 是 | 创建档案，参数 `CreateProfileReq` |
| `wellness.profile.update` | owner:write | 是 | 更新档案，参数 `{id, ...UpdateProfileReq}` |
| `wellness.profile.delete` | owner:write | 是 | 软删除档案及子预算/情景，参数 `{id}` |
| `wellness.budgets.list` | owner:read | 否 | 预算列表，参数 `{page?, page_size?, profile_id?, subject_id?}` |
| `wellness.budget.create` | owner:write | 是 | 创建医疗/长期照护预算，参数 `CreateBudgetReq` |
| `wellness.budget.update` | owner:write | 是 | 更新预算，参数 `{id, ...UpdateBudgetReq}` |
| `wellness.budget.delete` | owner:write | 是 | 删除预算，参数 `{id}` |
| `wellness.scenarios.list` | owner:read | 否 | 健康寿命情景列表，参数 `{page?, page_size?, profile_id?, subject_id?}` |
| `wellness.scenario.create` | owner:write | 是 | 创建情景，参数 `CreateScenarioReq` |
| `wellness.scenario.update` | owner:write | 是 | 更新情景，参数 `{id, ...UpdateScenarioReq}` |
| `wellness.scenario.delete` | owner:write | 是 | 删除情景，参数 `{id}` |
| `wellness.retirement_suggestions` | owner:read | 否 | 只读退休事件建议，参数 `{id, start_month?}`；不写退休方案 |

财务健康 `finance.health.findings` 已支持 `category=wellness` 只读分类（档案不完整/预算未确认/保险保障参考缺口）。

### 2.8 基础日历（`internal/modules/calendar`，2026-12-21 新增）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `calendar.day` | owner:read | 否 | 查询单日日历（工作日/周末/法定节假日/调休），参数 `{date:'YYYY-MM-DD'}` |
| `calendar.month` | owner:read | 否 | 查询整月日历，参数 `{year, month}` |
| `calendar.range` | owner:read | 否 | 查询日期范围日历（最多 366 天），参数 `{from, to}` |
| `calendar.holidays` | owner:read | 否 | 查询年度法定节假日区间，参数 `{year}` |
| `calendar.meta` | owner:read | 否 | 查询数据源、内置支持年份与今日日历，无参数 |

基础日历为平台只读能力，不写业务数据；美食优惠规则 `workday/weekend/holiday` 已接入同一数据源。详见 [基础日历](../calendar/index.md)。

### 2.9 美食店铺标签（`zzz/food`，2026-12-21 新增）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `food.merchant_tag.list` | owner:read | 否 | 店铺标签列表，参数 `{merchant_id, tag_type?}` |
| `food.merchant_tag.create` | owner:write | 是 | 新建店铺标签，参数 `{merchant_id, tag_type: pro/con, tag, sort_order?}` |
| `food.merchant_tag.update` | owner:write | 是 | 修改店铺标签，参数 `{id, tag_type?, tag?, sort_order?}` |
| `food.merchant_tag.delete` | owner:write | 是 | 删除店铺标签，参数 `{id}` |

### 2.10 投资分析导入复核（`zzz/ia`，2026-12-21 新增）

| 动作 | 作用域 | 写 | 说明 |
|---|---|---|---|
| `ia.import.review.batches` | owner:read | 否 | 导入待复核批次列表，参数 `{status?, account_id?, page?, page_size?}` |
| `ia.import.review.rows` | owner:read | 否 | 待复核行列表，参数 `{batch_id?, status?, account_id?, page?, page_size?}` |
| `ia.import.review.row.get` | owner:read | 否 | 单行详情，参数 `{id}` |
| `ia.import.review.confirm` | owner:write | 是 | 确认导入单行，参数 `{id, note?}`；重复交易不新增流水 |
| `ia.import.review.ignore` | owner:write | 是 | 忽略单行，参数 `{id, note?}` |
| `ia.import.review.reimport` | owner:write | 是 | 修正后重导，参数 `{id, ...ImportTransactionItem}` |
| `ia.import.review.batch` | owner:write | 是 | 批量确认/忽略，参数 `{ids:[], action:'confirm'\|'ignore', note?}`，单次最多 200 行，返回逐行结果 |
| `ia.import.review.export` | owner:read | 否 | 按筛选导出复核行 CSV（最多 5000 行），参数 `{batch_id?, status?, account_id?}`，返回 `{content_type, csv}` |

---

## 3. 注册与调用路径

- 各模块在 `Init` 中通过 `modules.Get("integration").(interface{ Actions() *action.Registry })` 获取动作注册表并注册动作。
- 现有 HTTP 网关：`GET /api/v1/integration/actions`、`POST /api/v1/integration/actions/:name`。
- MCP 端点：`POST /api/v1/integration/mcp`（JSON-RPC `tools/list` / `tools/call`），工具名把 `.` 转为 `_`（例如 `goals_projection`、`wealth_overview`）。
- 调用审计由集成模块统一写入，无需各业务动作重复记录；写动作可通过 `request_id` 使用幂等缓存。

---

## 4. 测试状态

- 单元测试：`zzz/financehealth/integration_actions_test.go`、`zzz/goals/integration_actions_test.go`、`zzz/wealth/integration_actions_test.go`、`zzz/rebalance/integration_actions_test.go`、`internal/modules/backup/integration_actions_test.go`、`zzz/wellness/integration_actions_test.go`、`internal/modules/calendar/calendar_test.go`、`zzz/food/integration_actions_test.go`、`zzz/ia/integration_actions_test.go` 验证动作注册、作用域与 Mutating 标记；`go build ./...` 与 `go test -short ./zzz/financehealth ./zzz/goals ./zzz/wealth ./zzz/rebalance ./zzz/wellness ./zzz/food ./zzz/ia ./internal/modules/backup ./internal/modules/calendar` 通过。2026-12-21 实际注册表核对（含 `internal/modules/integration` 自身注册的 `integration.ping`）：动作总数 **145**（asset 46 / goodser 20 / ia 18 / food 14 / wellness 14 / rebalance 8 / goals 7 / backup 5 / calendar 5 / financehealth 4 / observability 2 / wealth 1 / integration 1），此前文档中的 110 基线少计 3 个，已按注册表实测修正；以实际 `/integration/actions` 为准。动作网关向业务动作透传调用者 `user_id` 与管理员标记，Wellness/Goals/Rebalance/FinanceHealth 的 MCP 动作按真实用户范围过滤（管理员才拥有全局范围）；管理员 JWT 才视为全量作用域，普通 JWT 仅获得常规个人作用域；动作日志中的口令/密钥字段会递归脱敏。
- 生产验收（2026-12-17 通过）：`GET /integration/actions` 返回 110 个动作，包含 financehealth/goals/wealth/rebalance/backup/observability 全部新动作；创建 `UATPROD-` `owner:read` OpenClaw API Key（id=14）调用 MCP `tools/list` 返回 55 个工具（含 `goals_list`/`wealth_overview`/`observability_status`/`backup_modules_list` 等），`tools/call` 调用 `wealth_overview` 成功（`isError=false`）；验收后删除 API Key，残留 0；管理员生产动作目录页面回归通过。
- 前端动作目录（本地实现）：`Go-Frontend-Core` 集成管理新增「动作目录」页签，读取 `GET /api/v1/integration/actions`，支持按动作名/说明关键字、作用域（owner:read/owner:write）与只读/写入类型筛选，展示作用域、`mutating` 标记、MCP 工具名（`.` 转 `_`）与参数 Schema JSON；本地 `npm run typecheck`、`npm run build`（12.87s，1608 modules）通过；真实页面联调与权限验收待网络恢复后执行。
