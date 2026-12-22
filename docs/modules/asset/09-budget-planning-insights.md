# 预算组、月度计划与支出洞察（WFO-28 / WFO-29）

> 代码：`zzz/asset/budget_plan_model.go`、`budget_plan_repository.go`、`budget_plan_service.go`、`budget_plan_handler.go`
> 路由：`/api/v1/zzz-asset` 下的预算组与支出洞察接口
> 迁移：`migrations/postgres/043_budget_plan.sql`
> 权限：复用 `asset.budget.read/create/update/delete`（与既有 `/budgets` 接口一致）

---

## 1. 数据模型

- `zzz_budget_group`：预算组（可选财务主体、名称、CNY、默认结转开关 `rollover_default`、状态 active/paused/archived、备注、软删除与审计字段）。
- `zzz_budget_group_item`：预算组分类项（关联资产分类可空、名称、默认月预算 `default_monthly_amount`、`rollover`、`include_in_stats`、排序、状态、备注）；同一预算组内分类不可重复。
- `zzz_budget_month_override`：单月覆盖（`group_id`、`item_id`、`period_key` YYYY-MM、覆盖金额、备注），同一分类项同一月份唯一。

---

## 2. API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/zzz-asset/budget-groups?subject_id=&status=` | `asset.budget.read` | 预算组列表（含分类项） |
| POST | `/api/v1/zzz-asset/budget-groups` | `asset.budget.create` | 创建预算组 |
| GET | `/api/v1/zzz-asset/budget-groups/:id` | `asset.budget.read` | 预算组详情（含分类项） |
| PUT | `/api/v1/zzz-asset/budget-groups/:id` | `asset.budget.update` | 更新预算组 |
| DELETE | `/api/v1/zzz-asset/budget-groups/:id` | `asset.budget.delete` | 软删除预算组 |
| GET | `/api/v1/zzz-asset/budget-groups/:id/items` | `asset.budget.read` | 分类项列表 |
| PUT | `/api/v1/zzz-asset/budget-groups/:id/items` | `asset.budget.update` | 全量替换分类项（同时清理旧单月覆盖） |
| GET | `/api/v1/zzz-asset/budget-groups/:id/plan?period_key=YYYY-MM` | `asset.budget.read` | 月度计划：覆盖/结转/有效预算/支出/剩余/使用率 |
| PUT | `/api/v1/zzz-asset/budget-groups/:id/overrides/:period_key` | `asset.budget.update` | 全量替换该月单月覆盖 |
| DELETE | `/api/v1/zzz-asset/budget-groups/:id/overrides/:period_key` | `asset.budget.update` | 清除该月全部单月覆盖 |
| POST | `/api/v1/zzz-asset/budget-groups/:id/copy` | `asset.budget.update` | 复制源月覆盖到目标月（覆盖目标月已有覆盖） |
| GET | `/api/v1/zzz-asset/spending-insights?subject_id=&as_of_month=YYYY-MM&months=6&top_n=10` | `asset.budget.read` | 支出洞察 |

> Swagger 覆盖：预算组全部 11 条路由（`/budget-groups` CRUD、`/items`、`/plan`、`/overrides/{period_key}`、`/copy`）与 `GET /zzz-asset/spending-insights` 已补充 `@Summary/@Tags/@Accept/@Produce/@Param/@Success/@Failure/@Router` 与 `@Security BearerAuth` 注解，并随 `api/swagger/swagger.json` 重建发布。

### 2.1 请求示例

创建预算组：

```json
{
  "subject_id": 1,
  "name": "家庭月度预算",
  "currency": "CNY",
  "rollover_default": true,
  "status": "active",
  "note": ""
}
```

全量替换分类项：

```json
PUT /api/v1/zzz-asset/budget-groups/:id/items
{
  "items": [
    {"category_id": 12, "name": "餐饮", "default_monthly_amount": "1500", "rollover": true, "sort_order": 1},
    {"category_id": null, "name": "其他支出", "default_monthly_amount": "800", "rollover": false, "sort_order": 2}
  ]
}
```

单月覆盖：

```json
PUT /api/v1/zzz-asset/budget-groups/:id/overrides/2026-12
{
  "items": [{"item_id": 101, "amount": "2000", "note": "节日月"}]
}
```

复制月份：

```json
POST /api/v1/zzz-asset/budget-groups/:id/copy
{"from_period_key": "2026-12", "to_period_key": "2027-01"}
```

---

## 3. 月度计划与结转规则（WFO-28）

`GET /budget-groups/:id/plan`：

- 单月覆盖金额优先于 `default_monthly_amount`，返回 `has_override/override_amount/default_monthly_amount`。
- `rollover=true` 的分类项计算结转 `rollover_carry_in`：
  - 从预算组创建月份（不早于目标月前 12 个月）逐月模拟：
    - 月可用 = 该月预算（覆盖或默认）+ 上期结转
    - 月剩余 = 月可用 − 该月分类支出；正剩余结转到下月，否则为 0
  - 当前月 `effective_budget = 当月预算（覆盖或默认）+ rollover_carry_in`
- 支出取已过账 expense 凭证中费用账户分录的 `ABS(amount_cny)`，按凭证期间与分类汇总；分类项 `category_id` 为空时使用当月全部支出。
- 每项输出 `spent/remaining/usage_percent/exceeded`；组汇总输出 `total_budget/total_spent/total_remaining`。
- 金额全部为 4 位小数规范化字符串。
- `copy` 将源月单月覆盖行复制到目标月（先清空目标月已有覆盖再插入），返回 `copied` 数量与目标月计划。

---

## 4. 支出洞察（WFO-29）

`GET /spending-insights` 参数：

- `subject_id` 可选（不传统计全部主体）
- `as_of_month`：YYYY-MM，默认当前月
- `months`：统计窗口月数，默认 6，范围 1–24（包含 `as_of_month` 向前 N 个月）
- `top_n`：分类/最大单笔条数，默认 10，范围 1–50

响应：

- `as_of_month/from_month/to_month/months`
- `total_expense`、`monthly_average`、`current_month_expense`、`previous_month_expense`、`mom_change_percent`（上月为 0 时不返回）
- `top_categories`：按窗口内累计支出降序，返回 `amount/share_percent/current_month_amount/previous_month_amount/change_percent`（上月为 0 不返回环比）
- `monthly_trend`：逐月 `total` 与该月最高支出分类 `top_category/top_category_amount`
- `largest_expenses`：窗口内最大单笔支出凭证（日期、商户、备注、分类、金额）
- `highlights`：最高分类、当前月环比、最大单笔支出文字摘要

支出口径与预算一致：已过账（`posted`）费用凭证、费用账户分录、`ABS(amount_cny)`，按凭证发生时间过滤。

---

## 5. 测试状态

- 单元测试（`zzz/asset/budget_plan_test.go`）：
  - `TestBudgetMonthHelpers`：月份加减与区间列表
  - `TestComputeBudgetGroupPlanRolloverOverrideAndSpend`：单月覆盖优先、上月剩余结转、有效预算、使用率与超支、组汇总
  - `TestBuildSpendingInsights`：总支出/月均/环比、Top 分类占比与环比、月度趋势、最大单笔支出、摘要
  - 全部通过；`go build ./...`、`go test -short ./zzz/asset` 通过
- PG 测试（`zzz/asset/budget_plan_pg_test.go`）：`TestBudgetGroupPlanAndInsightsPostgres` 覆盖预算组/分类项创建、单月覆盖、计划计算、月份复制、清除覆盖、支出洞察调用与软删除；2026-12-17 开发库应用迁移 043 后执行通过（定点 59.2s；完整 `./zzz/asset` PG 包 884.2s）。修正测试对 rollover=true 的预期：清除 2027-01 覆盖后应结转 2026-12 未用预算 1200，有效预算=1000+1200=2200。本地真实页面预算规则/预算组月度计划/支出洞察回归通过；生产待部署验收。
- 生产（2026-12-17 验收通过）：数据库 applied=44，`/zzz-asset/budget-groups` 与 `/spending-insights` 200；使用 `UATPROD-20261217-1282` 分类/预算组完成创建→分类项 1000→单月覆盖 1200→复制到 2027-01→清除覆盖→删除预算组与分类，清理残留 0；管理员/viewer 生产页面回归通过（viewer 无新建预算组按钮）。
- 前端页面（WFO-30，本地实现）：`Go-Frontend-Core` `59c1d45` 升级资产「预算」Tab：默认「预算组月度计划」（预算组 CRUD/主体/状态、分类项全量配置、单月覆盖保存/清除、月度计划汇总/结转/使用率、复制月份）、「支出洞察」（主体/月份/月数/TopN 筛选、汇总卡片、摘要、Top 分类、月度趋势条、最大单笔）与「旧版预算与分类规则」（按需加载）；新增 `types/asset.ts` 与 `api/asset.ts` 对应封装；本地 `npm run typecheck`、`npm run build`（12.39s，1582 modules）通过；真实页面联调与权限验收待网络恢复后执行。
