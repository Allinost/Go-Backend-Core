# 资产管理（asset）

> 代码：`zzz/asset`
> 路由：`/api/v1/zzz-asset`
> 规划：[zzz-food-asset-v3-plan-2026-11-29.md](../../plans/zzz-food-asset-v3-plan-2026-11-29.md) · [财务域主规划](../../plans/gbc-finance-master-plan-2026-12-03.md)
> 数据字典：[data-dictionary.md](data-dictionary.md)
> 汇率同步：[05-fx-sync.md](05-fx-sync.md)
> 券商导入：[07-broker-import.md](07-broker-import.md)
> 定位：资产总账 + 储值/续费 + 收支账单 + 资产统计；投资交易/持仓真值仍在 `zzz/ia`。
> 前端入口（2026-12-22 页面整合）：`/modules/zzz/asset` 左侧分组为「总览与诊断 / 规划与退休 / 主体与资产 / 账务与报表 / 保障与提醒」（11 个导航项）：财富总览合并原资产总览与财富总览（综合财富 / 资产总览子页签）；账户主体（账户 / 主体，默认账户在左）、资产条目（储值 / 续费 / 固定资产）、账务管理（收支流水 / 记账凭证 / 凭证回收站）、预算与报表（预算组计划 / 支出洞察 / 预算与分类规则 / 月度账单 / 年度报表）为子页签页面；复合页由 `src/views/modules/zzz/asset/navigation.ts` 声明并经 `?tab=&sub=` 双向同步（刷新/深链保持定位）；旧 `overview/wealth/subjects/accounts/stored/renewal/fixed/ledger/journals/trash/budget/bills/report` 深链由 `resolveAssetRouteTab` 映射兼容；个人健康已独立为 `/modules/zzz/wellness` 业务模块（旧 `asset?tab=wellness` 重定向到新模块）。整合记录见 [ia-asset-page-integration-2026-12-22.md](../../plans/ia-asset-page-integration-2026-12-22.md)。
> 子域融合（2026-12-21）：`zzz/goals`、`zzz/wealth`、`zzz/rebalance`、`zzz/financehealth` 与 `zzz/retirement` 一样作为 `zzz/asset` 子域由同一宿主初始化/权限播种/集成动作注册并挂载路由，不再在 `cmd/server/main.go` 注册独立顶层模块；旧 `/api/v1/zzz-goals`、`/api/v1/zzz-wealth`、`/api/v1/zzz-rebalance`、`/api/v1/financehealth` 已移除，统一迁移为 `/api/v1/zzz-asset/{goals,wealth,rebalance,financehealth,retirement}`。

---

## 1. 已实现

### 1.0 财务主体（M0-01）

```text
GET/POST      /api/v1/zzz-asset/subjects
GET/PUT/DELETE /api/v1/zzz-asset/subjects/:id
GET/POST/DELETE /api/v1/zzz-asset/subjects/:id/members
GET/POST/DELETE /api/v1/zzz-asset/accounts/:id/shares
```

- 个人 / 家庭 / 组织主体树
- 主体成员角色：owner / editor / viewer
- 账户共享：read / write，可设过期时间
- 统计口径 `Countable`：managed/third_party 恒不计，joint 只进家庭，主体/账户统计开关生效
- `GET /overview?scope=person|family|include_managed|include_hidden&subject_id=` 按主体过滤

### 1.0.1 复式记账（M0-02）

```text
GET/POST       /api/v1/zzz-asset/journals
GET/DELETE     /api/v1/zzz-asset/journals/:id
POST           /api/v1/zzz-asset/journals/transfer
POST           /api/v1/zzz-asset/journals/:id/refund
GET            /api/v1/zzz-asset/journals/reconciliation
GET            /api/v1/zzz-asset/journals/bills/monthly
GET            /api/v1/zzz-asset/journals/trash
POST           /api/v1/zzz-asset/journals/trash/:id/restore
POST           /api/v1/zzz-asset/journals/trash/purge
```

- 凭证 + 分录；`amount` / `amount_cny` 均为 string，`NUMERIC(20,4)`
- 同币种 `SUM(amount)=0`；跨币种 `SUM(amount_cny)=0`
- 转账支持跨币种；退款按原凭证反向冲销
- 凭证删除进回收站，30 天可恢复
- `source+external_id` 幂等
- 账户 `balance` 始终等于已过账分录合计
- 期初：`2027-01-01`，USD 按汇率折算，缺汇率迁移失败
- 账户主体隔离（2026-12-21）：凭证创建/转账/退款/删除/回收站恢复/规则应用与流水创建/批量导入/修改/删除按分录或流水所属账户执行 `CanWriteAccount` 鉴权；凭证/流水详情、列表、导出、回收站、复式对账与复式账单按 `CanReadAccount` 过滤或拒绝；无主体历史账户与主体暂无成员保持原有兼容；管理员与 MCP 管理员（Action `Admin=true`、All 范围）保持全量能力，普通 MCP 调用按归属用户隔离。无权访问返回 `ErrForbidden`（HTTP 403）。

### 1.0.2 账户增强与汇率（M0-03）

- 账户创建/更新支持：`subject_id`、`ownership`、`include_in_stats`、`share_scope`、`linked_account_id`、`bill_currency`
- `ownership`：own / joint / managed / third_party
- `share_scope`：private / household / custom
- `linked_account_id` 做资金链去重，服务层检测环
- 汇率每日自动同步：`asset_fx_sync`（北京时间 08:20，UTC 00:20），主源 open.er-api.com，备用 Frankfurter
- 手动同步：`POST /api/v1/zzz-asset/fx-rates/sync`
- 详见 [05-fx-sync.md](05-fx-sync.md)

### 1.0.3 M1-M3 后端

- 预算：`/budgets`、`/budgets/progress`
- 分类规则：`/rules`、`/rules/dry-run`、`/journals/:id/apply-rules`，auto 规则在创建凭证时自动补分类
- 提醒：`/reminders`、`/reminders/:id/read`、`/reminders/scan`；每日 00:50 扫描信用卡/预算/保费
- 保险：`/insurance/policies`、被保人、`/insurance/premiums`、缴费入账
- 详见 [03-api-design.md](03-api-design.md) 与 [data-dictionary.md](data-dictionary.md)

### 1.0.4 M4-M5 后端

- 年度报表：`/reports/annual`
- 税务 CSV：`/reports/tax/export`
- 年度归档：`/reports/archive`、`/reports/archives`
- `zzz_ia_accounts.subject_id`，资产-投资对账支持 `subject_id` 过滤
- 券商只读接入待后续

### 1.1 分类

```text
GET/POST      /api/v1/zzz-asset/categories?kind=
PUT/DELETE    /api/v1/zzz-asset/categories/:id
```

- 多级分类（`parent_id`）
- kind：`stored_value` / `renewal` / `income` / `expense`
- 是否计入统计、排序、颜色
- 删除前检查条目/流水引用

### 1.2 账户

```text
GET/POST      /api/v1/zzz-asset/accounts
GET/PUT/DELETE /api/v1/zzz-asset/accounts/:id
```

- 类型：银行卡、信用卡、现金、投资账户、储值账户、其他
- 币种：默认 CNY，支持 USD
- 余额/可用余额/额度/账单日/还款日
- `include_in_assets` 独立开关
- 流动性：`liquid` / `short_term` / `long_term` / `fixed` / `liability`
- `ia_account_id` 关联投资分析账户 UUID（`zzz_ia_accounts.id`），前端账户弹窗可选关联

### 1.3 条目（储值/续费/固定资产）

```text
GET/POST      /api/v1/zzz-asset/items
GET/PUT/DELETE /api/v1/zzz-asset/items/:id
```

- 分类、账户关联、供应商
- 金额/余额、周期（monthly/quarterly/yearly/once）
- 下次续费日、到期日、自动续费
- 是否计入资产、流动性
- `source_type/source_ref` 预留美食储值、OpenClaw 等来源

### 1.4 估值

```text
GET/POST /api/v1/zzz-asset/valuations
```

- 账户或条目估值历史
- 来源：manual / ia / openclaw

### 1.5 流水

```text
GET/POST      /api/v1/zzz-asset/ledger
GET/PUT/DELETE /api/v1/zzz-asset/ledger/:id
```

- 类型：income / expense / transfer / revalue / fee / interest
- 分类、账户/条目、币种、时间、来源、外部 ID
- 分页 + 时间/分类/账户/来源筛选
- 导出：`GET /api/v1/zzz-asset/ledger/export` 返回 CSV（同筛选条件，前端「导出 CSV」按钮）
- 余额回写：创建/修改/删除流水时在事务内同步 `zzz_asset_account.balance`（income/interest/revalue 增加，expense/fee/transfer 扣减），并支持 `source+external_id` 幂等
- 批量导入：`POST /api/v1/zzz-asset/ledger/batch`，请求体 `{ "source": "import", "entries": [...] }`，单次最多 10000 条，返回逐行 created/duplicate/failed 结果
- 主体隔离：流水创建/修改/删除/批量导入逐账户校验 `CanWriteAccount`，详情/列表/导出按 `CanReadAccount` 过滤（含已删除账户的历史流水）；幂等命中的已有流水与外部幂等键同样校验，防止越权读写他人主体账户；`account_id` 为空的历史流水保持兼容。

### 1.6 报表

```text
GET /api/v1/zzz-asset/overview
GET /api/v1/zzz-asset/bills/monthly?year=&month=
GET /api/v1/zzz-asset/bills/yearly?year=
```

资产总览：

- 总资产/总负债/净资产
- 按流动性、账户类型、币种
- 默认折算 CNY；缺汇率时列入 `missing_fx`
- 信用卡按负债处理
- 条目关联账户时不重复计入

账单：

- 月度/年度收入、支出、结余
- 按分类、来源统计
- 递归子分类汇总；账单分类可点击钻取到对应流水

### 1.6.1 ia 估值与对账

```text
GET /api/v1/zzz-asset/accounts/:id/ia-valuation
GET /api/v1/zzz-asset/reconciliation
```

- 资产账户 `ia_account_id` 关联 `zzz_ia_accounts.id`
- 估值接口读取 ia 账户总成本/市值/盈亏/现金/持仓数
- 对账接口对比资产账户余额与 ia 市值，返回 `ok` / `diff` / `missing`
- 前端账户弹窗可读取 ia 估值并一键填入余额（保存后生效）
- 总览页展示 ia 对账卡片，并显示对账指标质量契约（metrics/data_quality/warnings/N/A 原因/口径）

### 1.7 汇率

```text
GET /api/v1/zzz-asset/fx-rates
PUT /api/v1/zzz-asset/fx-rates
```

- `1 单位 currency = N CNY`
- 取每个币种最新日期
- 自动同步按 Provider 优先级 open-er-api → sina → frankfurter，每日 00:20 执行并在启动时检查补同步（`POST /fx-rates/sync` 可手动触发）；手动写入标记 `manual` 且自动同步不覆盖同日手动值
- `GET /fx-rates/resolve` 支持历史最近可用、直接/反向/传递推导、GBp/GBX 归一化与过期标记；OpenClaw/外部系统可通过现有 PUT 或同步接口写入规则允许的汇率

### 1.8 图表偏好

```text
GET    /api/v1/zzz-asset/chart-preferences
PUT    /api/v1/zzz-asset/chart-preferences
DELETE /api/v1/zzz-asset/chart-preferences/:key
```

- 按用户 + chart_key 保存
- config 为 JSONB，可存图表类型、维度、指标、排序、显示开关
- 前端做可配置图表时读取

### 1.9 资产快照 / 图表数据

```text
POST /api/v1/zzz-asset/snapshots
GET  /api/v1/zzz-asset/snapshots?from=&to=
GET  /api/v1/zzz-asset/charts/composition
GET  /api/v1/zzz-asset/charts/trend?months=12
```

- 快照：按日期 upsert 总资产/总负债/净资产 + 流动性/账户类型/币种结构
- 图表组合：当前资产结构（流动性/账户类型/币种）
- 趋势：近 N 个月的资产/负债/净资产 + 收入/支出/结余
- 当前月没有快照时，用实时总览补点
- 已注册调度任务 `asset_daily_snapshot`（每天 00:05，可手动触发），自动生成当天快照
- 账单分类统计额外返回 `category_rollup`：子分类金额向上汇总到父分类

### 1.10 退休规划

退休规划已重构为独立领域包 `zzz/retirement`（纯引擎 `zzz/retirement/engine`）+ 资产模块 Provider 适配；旧单表模型与旧 `/retirement/simulate` 接口已删除。完整数据模型、Provider、引擎、FinanceHealth 检查器与前端说明见 [`docs/modules/retirement/index.md`](../retirement/index.md)。

```text
GET/POST        /api/v1/zzz-asset/retirement/plans
GET/PUT/DELETE  /api/v1/zzz-asset/retirement/plans/:id
PUT             /api/v1/zzz-asset/retirement/plans/:id/{stages|benefits|events|asset-links|liabilities|scenarios}
POST            /api/v1/zzz-asset/retirement/plans/:id/derive-baseline?months=6|12|24
POST            /api/v1/zzz-asset/retirement/plans/:id/simulate
POST            /api/v1/zzz-asset/retirement/plans/:id/compare
GET             /api/v1/zzz-asset/retirement/plans/:id/runs
GET             /api/v1/zzz-asset/retirement/plans/:id/runs/:run_id
GET             /api/v1/zzz-asset/retirement/plans/:id/export.csv
GET             /api/v1/zzz-asset/retirement/plans/:id/export.json
```

权限：`asset.retirement.read/create/update/delete`；`simulate` 为只读，但 `save_run=true` 需 `update`。金额使用固定精度 4 位字符串，收益率小数（0.03=3%），日期 `YYYY-MM`/`YYYY-MM-DD`。

---

## 2. 迁移

`migrations/postgres/012_asset.sql`

| 表 | 用途 |
|---|---|
| `zzz_asset_category` | 多级分类 |
| `zzz_asset_account` | 账户 |
| `zzz_asset_item` | 储值/续费/固定资产条目 |
| `zzz_asset_valuation` | 估值历史 |
| `zzz_asset_ledger` | 收支/转账/调整流水 |
| `zzz_asset_fx_rate` | 汇率 |
| `zzz_asset_chart_pref` | 图表偏好（已建表，API 待做） |
| `zzz_asset_retirement_plan` | 旧退休方案表：已由迁移 `046_retirement_plan.sql` 转换并删除，保留迁移报告 `zzz_retirement_migration_report` |

---

## 3. 权限

- `asset.category` read/create/update/delete
- `asset.account` read/create/update/delete
- `asset.item` read/create/update/delete
- `asset.ledger` read/create/update/delete
- `asset.valuation` read/create
- `asset.report` read
- `asset.fx` read/update

默认角色：`editor`（除 delete）、`viewer`（只读）。

---

## 3. 前端

Go-Frontend-Core 已接入：

- 路由：`/modules/zzz/asset`
- API：`src/api/asset.ts`
- 类型：`src/types/asset.ts`
- 页面：`src/views/modules/zzz/asset/index.vue`
- 导航：`src/views/modules/zzz/asset/navigation.ts`（5 组 11 项：总览与诊断 / 规划与退休 / 主体与资产 / 账务与报表 / 保障与提醒；复合页子页签由 `?tab=&sub=` 驱动）
- 子页签：财富总览（综合财富 / 资产总览）、账户主体（账户 / 主体，默认账户）、资产条目（储值 / 续费 / 固定资产）、账务管理（收支流水 / 记账凭证 / 凭证回收站）、预算与报表（预算组计划 / 支出洞察 / 预算与分类规则 / 月度账单 / 年度报表）、资产再平衡（配置模型 / 目标权重 / 再平衡工作表）、退休规划（7 页签）
- 支持：账户/条目新建编辑、记一笔、月度账单、趋势条形图、财富总览统计/对账/IA 估值、退休曲线 SVG；概览页与年度报表中的重复 IA 对账已移除，统一在综合财富页展示
- 独立模块：个人健康管理位于 `/modules/zzz/wellness`（见 [个人健康](../wellness/index.md)），资产页不再保留该 Tab

## 3.1 OpenClaw / MCP

已注册 MCP 工具：

- `asset_overview`
- `asset_category_list`
- `asset_account_list`
- `asset_item_list`
- `asset_ledger_list`
- `asset_ledger_create`（写，默认 `source=openclaw`，支持 `request_id` 幂等）
- `asset_bill_monthly`
- `asset_bill_yearly`
- `asset_fx_list`
- `asset_retirement_plan_get`（read）
- `asset_retirement_plan_create`（write，`request_id` 幂等）
- `asset_retirement_baseline_derive`（read）
- `asset_retirement_simulate`（read，新契约 `plan_id` 必填，拒绝旧参数与 `save_run=true`）
- `asset_retirement_compare`（read）

MCP 端点：`POST /api/v1/integration/mcp`，API Key 需要 `owner:read` / `owner:write`。

---

## 4. 待办

- 分类钻取图表联动（流水钻取已完成）
- 浏览器端到端冒烟与性能基线
- 资产数据字典补充
