# 资产管理数据字典

> 迁移：`migrations/postgres/012_asset.sql`、`013_asset_snapshot.sql`、`015_asset_ia_ref.sql`、`020_fin_subject.sql`、`021_asset_double_entry.sql`、`022_fin_opening.sql`、`023_fin_budget_rule.sql`、`024_fin_reminder.sql`、`025_fin_insurance.sql`
> 金额统一 `numeric(20,4)`，汇率 `numeric(20,8)`，JSON 统计字段为 `jsonb`。

## 1. 分类

### zzz_asset_category 多级分类

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| parent_id | bigint | 父分类，空=一级 |
| kind | varchar | stored_value/renewal/income/expense |
| name | varchar | 分类名 |
| sort_order | int | 排序 |
| color | varchar | 展示颜色 |
| include_in_stats | boolean | 是否计入统计 |
| deleted / deleted_at | boolean/timestamptz | 软删除 |

默认最多 3 级（业务层校验）。

## 2. 账户

### zzz_asset_account

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| name | varchar | 账户名 |
| account_type | varchar | bank_card/credit_card/cash/investment/stored_value/other |
| institution | varchar | 机构 |
| currency | varchar | CNY/USD |
| last4 | varchar | 卡号后四位 |
| balance | numeric | 余额 |
| available_balance | numeric | 可用余额 |
| credit_limit | numeric | 信用额度 |
| bill_day / repay_day | int | 账单日/还款日 |
| include_in_assets | boolean | 是否计入总资产/净资产 |
| liquidity_class | varchar | liquid/short_term/long_term/fixed/liability |
| ia_account_id | varchar(36) | 关联 `zzz_ia_accounts.id`（UUID） |
| subject_id | bigint | 所属财务主体 |
| ownership | varchar | own/joint/managed/third_party |
| include_in_stats | boolean | 账户级统计开关 |
| share_scope | varchar | private/household/custom |
| linked_account_id | bigint | 资金链去重主账户 |
| bill_currency | varchar | 信用卡账单币种 |
| status | varchar | active/inactive |
| note | text | 备注 |
| created_by / updated_by | varchar | 操作人 |

信用卡按 `liability` 处理，不计入资产合计，但计入负债/净资产。

## 2.1 财务主体（020）

| 表 | 说明 |
|---|---|
| `zzz_fin_subject` | 主体树：person/family/org、`include_in_stats`、软删除 |
| `zzz_fin_subject_member` | 主体成员角色 owner/editor/viewer，`(subject_id,user_id)` 唯一 |
| `zzz_asset_account_share` | 账户共享授权：read/write、过期时间，`(account_id,subject_id)` 唯一 |
| `zzz_fin_opening` | 期初余额记录，`(account_id,as_of)` 唯一，关联生成的 journal |

## 2.2 复式记账（021）

| 表 | 说明 |
|---|---|
| `zzz_asset_journal` | 凭证头：`entry_type`、双日期、`source+external_id` 幂等、`status` |
| `zzz_asset_posting` | 分录：`amount` 原币有符号金额，`amount_cny` 固化折算金额 |
| `zzz_asset_journal_trash` | 凭证回收站，`purge_after` 默认 30 天 |

系统分类：期初余额、汇兑损益、历史调整-收入/支出、应收应付（`kind=system`，不计统计）。

## 2.3 期初（022）

`zzz_fin_opening` 记录每个账户 `as_of=2027-01-01` 的期初余额与生成凭证。外币按 2027-01-01 前最新汇率折算；缺汇率迁移失败。

## 2.4 预算与规则（023）

| 表 | 说明 |
|---|---|
| `zzz_fin_budget` | 预算：主体/分类/周期/金额/币种/rollover |
| `zzz_fin_category_rule` | 分类规则：priority、match_field、keyword、金额区间、mode dry_run/auto |

## 2.5 提醒（024）

`zzz_fin_reminder`：kind、ref、due_date、priority、status、dedup_key、payload。`dedup_key` 唯一，重复扫描不会重复生成。

## 2.6 保险（025）

| 表 | 说明 |
|---|---|
| `zzz_insurance_policy` | 保单：保单号、险种、保额、保费、缴费频率、起止、净值开关、附件 JSON |
| `zzz_insurance_insured` | 被保人 |
| `zzz_insurance_premium` | 缴费期次：due_date、status、journal_id |

## 2.7 报表归档（026）

`zzz_fin_archive`：year、subject_id、scope、summary JSONB、row_count、created_by。用于年度报表归档。

## 2.8 投资主体（027）

`zzz_ia_accounts.subject_id`：投资分析账户归属财务主体，资产-投资对账可按主体过滤。

## 3. 条目

### zzz_asset_item

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| category_id | bigint | 多级分类 |
| name | varchar | 条目名 |
| item_type | varchar | stored_value/renewal/fixed |
| account_id | bigint | 关联账户 |
| vendor | varchar | 商户/供应商 |
| amount | numeric | 金额 |
| balance | numeric | 当前余额 |
| cycle | varchar | daily/weekly/monthly/yearly 等 |
| next_renew_at / expire_at | date | 下次续费/到期 |
| auto_renew | boolean | 自动续费 |
| include_in_assets | boolean | 是否计入资产 |
| liquidity_class | varchar | 流动性分类 |
| source_type / source_ref | varchar | 来源（manual/food/ia/openclaw/import） |
| note | text | 备注 |

## 4. 估值

### zzz_asset_valuation

| 列 | 类型 | 说明 |
|---|---|---|
| account_id / item_id | bigint | 账户或条目 |
| value | numeric | 估值 |
| currency | varchar | 币种 |
| valuation_date | date | 估值日期 |
| source | varchar | manual/ia/accrual 等 |
| note | text | 备注 |

关联 ia 账户时可通过 `GET /zzz-asset/accounts/:id/ia-valuation` 读取 ia 市值。

## 5. 流水

### zzz_asset_ledger

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| account_id / item_id | bigint | 关联账户/条目 |
| entry_type | varchar | income/expense/transfer/revalue/fee/interest |
| category_id | bigint | 收支分类 |
| amount | numeric | 金额 |
| currency | varchar | 币种 |
| occurred_at | timestamptz | 发生时间 |
| source | varchar | manual/food/ia/openclaw/import |
| external_id | varchar | 外部幂等 ID |
| note | text | 备注 |

## 6. 汇率与图表

### zzz_asset_fx_rate

| 列 | 类型 | 说明 |
|---|---|---|
| currency | varchar | 原币种 |
| rate_to_cny | numeric(20,8) | 1 单位币种 = N CNY |
| rate_date | date | 汇率日期 |
| note | text | 备注 |

### zzz_asset_chart_pref

| 列 | 类型 | 说明 |
|---|---|---|
| user_id | bigint | 用户 |
| chart_key | varchar | 图表标识 |
| config | jsonb | 图表类型/维度/指标/排序等 |
| updated_at | timestamptz | 更新时间 |

## 7. 退休方案

### zzz_asset_retirement_plan

| 列 | 类型 | 说明 |
|---|---|---|
| name | varchar | 方案名 |
| current_age / retire_age | int | 当前/目标退休年龄 |
| net_worth | numeric | 当前净资产 |
| monthly_expense / monthly_saving | numeric | 月支出/月储蓄 |
| expected_return / inflation | numeric(8,4) | 预期收益率/通胀率 |
| pension | numeric | 养老金 |
| scenario | varchar | conservative/base/optimistic |
| note | text | 备注 |

## 8. 快照

### zzz_asset_snapshot

| 列 | 类型 | 说明 |
|---|---|---|
| snap_date | date | 快照日期，唯一 |
| total_assets / total_liabilities / net_worth | numeric | 汇总 |
| by_liquidity | jsonb | 流动性分类汇总 |
| by_account_type | jsonb | 账户类型汇总 |
| by_currency | jsonb | 币种汇总 |

每日 00:05 由调度任务 `asset_daily_snapshot` 生成，也可手动 `POST /zzz-asset/snapshots`。
