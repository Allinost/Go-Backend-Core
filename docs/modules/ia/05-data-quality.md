# IA 指标质量契约（data_quality）

> 包：`internal/pkg/dataquality`
> 应用位置：IA 收益指标、IA 风险/集中度指标、资产账户与 IA 账户对账结果
> 目标：N/A 不再静默写成 0；每个指标都能解释数据质量、警告、计算口径、时间与不可用原因。

---

## 1. 统一契约

`dataquality.MetricResult`：

```json
{
  "value": 0.123456,
  "data_quality": "good",
  "warnings": [],
  "na_reason": "",
  "as_of": "2026-12-16",
  "method": "simple_period_return (V1 - V0 - F) / V0"
}
```

- `value`：指标数值；不可用为 `null`。
- `data_quality`：`good` / `partial` / `stale` / `unavailable`。
  - `good`：可直接使用。
  - `partial`：可计算但存在数据覆盖、估值回退、缺快照、缺失关联账户等警告。
  - `stale`：可计算但最新数据超过时效阈值（风险指标快照超过 7 天）。
  - `unavailable`：N/A，必须提供 `na_reason`。
- `warnings`：始终为数组，内容去重。
- `na_reason`：N/A 原因（仅在不可用时有值）。
- `as_of`：指标对应日期（`YYYY-MM-DD`）。
- `method`：计算口径/公式/方法标识。
- 指标级 `Aggregate`：全部不可用 → `unavailable`；部分不可用 → `partial`；否则取最差状态。

资产/IA 响应保留原有数值字段以兼容既有前端，同时新增：

- `metrics`：key → `MetricResult` 映射；
- 顶层 `data_quality`、`warnings`、`as_of`、`method` 汇总；
- 收益新增 `xirr_window`，风险新增 `annualized_window`、`drawdown_detail`。

---

## 2. IA 收益指标（`GET /api/v1/zzz-ia/analytics/returns`）

新增字段：

- `metrics`：`start_value`、`end_value`、`net_external_flow`、`simple_return`、`money_weighted`、`xirr`。
- `xirr_window`：`{ start_date, end_date, days, cash_flow_count }`，说明 XIRR 年化区间起点（最早外部资金流日期或结束日）、终点、天数与外部资金流笔数。
- 顶层 `data_quality` / `warnings` / `as_of`（结束日）/ `method`（`returns_analytics`）。

N/A 原因示例：

- `simple_return`：起始资产价值为 0。
- `money_weighted`：区间天数无效、起始资产不足或资金加权分母不大于 0。
- `xirr`：没有外部资金流 / 现金流不足 / 迭代未收敛或无解。

数据警告示例：

- 起始日无快照，已使用区间首个可得快照 X 作为基期；
- 起始日及区间内无快照，起始资产按 0 处理；
- 结束日无快照，结束资产使用当前持仓与现金估值。

---

## 3. IA 风险与集中度（`GET /api/v1/zzz-ia/analytics/risk`）

新增字段：

- `metrics`：`max_drawdown`、`annual_volatility`、`total_value`、`top1_weight`、`top5_weight`、`hhi`。
- `annualized_window`：`{ start_date, end_date, days, sample_days }`，年化波动率所用快照区间与样本数。
- `drawdown_detail`：
  - `peak_date` / `peak_value`
  - `trough_date` / `trough_value`
  - `max_drawdown`
  - `decline_days`
  - `recovery_date` / `recovery_days` / `recovered`
- 顶层 `data_quality` / `warnings` / `as_of` / `method`（`risk_metrics_snapshot`）。

口径：

- `max_drawdown`：`peak_to_trough_on_snapshot_values`；快照不足 2 份时 `value=null`，`na_reason` 说明原因。
- `annual_volatility`：`annualized_volatility_sample_stddev_sqrt252`；样本不足时 `value=null`。
- 快照时效：最新快照日期相对查询结束日（无结束日则相对今日）超过 7 天，回撤/波动率标记 `stale` 并附警告。
- 集中度：`market_value_weight` / `sum_squared_market_value_weight`；无持仓或持仓市值不大于 0 时 `value=null` 并说明 N/A 原因；存在缺少最新价而使用持仓成本估值的持仓时标记 `partial` 并附警告。

---

## 4. 资产账户 vs IA 账户对账（`GET /api/v1/zzz-asset/reconciliation`）

新增字段：

- `metrics`：`linked_count`、`matched_count`、`diff_count`、`missing_count`、`asset_total`、`ia_total`、`difference`。
- 顶层 `data_quality` / `warnings` / `as_of` / `method`（`asset_ia_account_balance_vs_ia_overview_value`）。

口径与 N/A：

- `difference = asset_total - ia_total`；无关联账户时 `asset_total`/`ia_total`/`difference` 为 `null`，`na_reason` 为“没有关联的投资分析账户，无法执行资产/投资对账”，整体 `data_quality=unavailable`。
- 存在缺失 IA 估值的关联账户时，对账合计不包含这些账户，相关指标标记 `partial` 并附警告。
- 存在账户余额差异时，`difference` 附差异账户数量警告；存在未关联资产账户的 IA 账户时附警告。
- 原 `items`、计数与合计字段保持不变以兼容前端。

---

## 5. 测试状态（2026-12-16）

- 已通过：`go test -short ./internal/pkg/dataquality ./zzz/ia ./zzz/asset`、`go build ./...`。
  - 契约构造、`value=null` + `na_reason`、警告去重与 `good→partial`、`stale`、`Aggregate` 单测；
  - `dateDaysBetween`、回撤恢复明细（已恢复/未恢复/非法索引）单测；
  - 对账质量（无关联账户 N/A、差异与缺失警告、正常缺口 0）单测。
- PG 集成：2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`，399.2s）通过；尚未部署生产，生产接口验收待生产更新后执行。
- 前端展示（本地实现）：`Go-Frontend-Core` 在 IA「收益率」与「风险指标」页新增统一 `MetricQualityPanel` 指标质量契约表（data_quality/警告/N/A 原因/口径），并展示 XIRR 年化窗口、最大回撤恢复明细（峰值/谷底/下跌天数/恢复情况）与年化波动率窗口；风险卡片在指标不可用时显示 N/A 与 `na_reason` 而非 0 值；资产总览 IA 对账卡片同样展示对账指标质量契约（linked/matched/diff/missing/asset_total/ia_total/difference）及无关联账户时的 N/A 原因与未关联 IA 账户提示；本地 `npm run typecheck`、`npm run build`（11.95s/1596 modules；对账展示 12.16s/1620 modules）通过；真实页面联调待网络恢复后执行。
