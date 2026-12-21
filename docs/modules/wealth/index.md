# 统一财富总览（Wealth，WFO-23 后端）

> 代码：`zzz/wealth`
> 宿主：`zzz/asset`（作为资产管理子域挂载，不再注册独立顶层模块）
> 路由：`/api/v1/zzz-asset/wealth`（原 `/api/v1/zzz-wealth` 已移除）
> 迁移：无（读取已有资产/投资表）
> 权限：`wealth.read`（editor/viewer 默认补只读；管理员通配权限可用）
> 目标：在资产账户与投资分析账户之间建立统一 CNY 财富聚合口径，避免关联 IA 包装账户重复计入，并输出对账差异与指标质量。

---

## 1. API

```http
GET /api/v1/zzz-asset/wealth/overview?subject_id=
```

- `wealth.read` 权限；登录后访问。
- `subject_id` 可选：按财务主体精确过滤资产账户与投资分析账户；关联主体时独立资产条目不计入（独立条目无主体归属）。
- 响应 `data` 结构：

| 字段 | 说明 |
|---|---|
| `as_of` / `currency` / `subject_id` | 估值日、统一币种（CNY）、过滤主体 |
| `totals.total_assets` | 合并总资产 = 非关联资产部分总资产 + 投资账户总价值（含现金） |
| `totals.total_liabilities` | 资产部分负债（信用卡/`liquidity_class=liability` 账户） |
| `totals.net_worth` | 合并净资产 = 合并总资产 − 合并总负债 |
| `totals.liquid_assets` | 非关联流动资产账户/独立条目 + 投资账户现金净额 |
| `totals.investment_value` | 投资分析账户持仓市值 + 现金净额（CNY） |
| `assets.total_assets / total_liabilities / net_worth / liquid_assets` | 资产部分汇总（不含已关联 IA 的包装账户） |
| `assets.by_liquidity / by_account_type / by_currency / missing_fx` | 资产维度拆分与缺汇率币种 |
| `investments.total_value_cny / cost_cny / cash_balance_cny / unrealized_pnl / accounts / items` | 投资账户汇总与逐账户明细（持仓数、成本、现金、未实现收益、告警） |
| `reconciliation.linked_count / matched_count / diff_count / missing_count / items` | 资产账户 ↔ IA 账户关联对账：`asset_balance_cny` vs `ia_value_cny`，差异 < 0.01 为 `ok`，否则 `diff`；IA 账户缺失为 `missing` |
| `metrics / data_quality / warnings` | 统一 `internal/pkg/dataquality` 指标契约：`asset_total_assets`、`asset_total_liabilities`、`asset_net_worth`、`investment_value`、`total_assets`、`total_net_worth`、`liquid_assets` |

---

## 2. 聚合口径与去重规则

1. **资产账户**：与资产模块 `Overview` 保持一致：
   - 仅计入 `include_in_assets=true` 且账户类型非 `expense` / `revenue` 的账户；
   - 信用卡或 `liquidity_class=liability` 计入负债；其余计入资产，`liquidity_class=liquid` 同时计入流动资产；
   - 使用资产模块最新 `zzz_asset_fx_rate` 汇率折算 CNY；缺汇率时跳过并记录 `missing_fx`/告警。
2. **独立资产条目**：与资产模块一致，仅计入未挂账户（`account_id IS NULL`）、`include_in_assets=true` 且非 `renewal` 的条目（`balance` 为 0 时回退 `amount`）；关联 `subject_id` 查询时不纳入。
3. **投资分析账户**：按账户聚合 `zzz_ia_positions`（`status='holding'`，`last_price` 为空/≤0 回退 `avg_cost`）与 `zzz_ia_cash_flows` 现金净额（`deposit/transfer_in` 为正，其余为负）；原币按 `zzz_ia_fx_rates` 最新汇率折算 CNY（兼容 `CNY->ccy` 与 `ccy->CNY` 键）；缺汇率跳过并告警。
4. **去重**：资产账户 `ia_account_id` 指向存在的 IA 账户时视为包装账户，不再计入资产部分，仅以 IA 账户价值计入投资部分，并在 `reconciliation` 给出余额差异。
   - IA 账户缺失时：对账记 `missing`，同时回退将该资产账户余额计入资产部分并告警，避免总财富丢失。
5. **一致性**：在无缺汇率/无缺失关联/无差异场景下满足：
   - `totals.total_assets = assets.total_assets + investments.total_value_cny`
   - `totals.net_worth = totals.total_assets - totals.total_liabilities`
   - `totals.liquid_assets = assets.liquid_assets + investments.cash_balance_cny`
   - `investments.total_value_cny = Σ investments.items[].total_value_cny`
   - `investments.unrealized_pnl = Σ (持仓市值 − 持仓成本)`

---

## 3. 测试状态

- 单元测试（`zzz/wealth/wealth_test.go`）：`TestBuildWealthOverviewConsistencyAndDedup` 覆盖资产/投资/关联包装账户去重、差异与缺失对账、独立条目与续费项过滤、缺汇率告警、指标质量 `partial`；`TestBuildWealthOverviewNoDoubleCountMatched` 覆盖关联账户匹配场景与口径一致性；`TestSeedPermissionsWealth` 覆盖权限 seed 与保留其他模块权限。`go build ./...`、`go test -short ./zzz/wealth` 通过。
- PG 测试（`zzz/wealth/wealth_pg_test.go`）：`TestWealthOverviewAggregationPostgres` 覆盖真实表聚合、包装账户去重、对账差异与指标值；2026-12-17 执行通过（完整 `./zzz/wealth` PG 包 55.5s；修正测试中 raw SQL 占位符为 `$1/$2`）。本地真实页面回归 `/modules/zzz/wealth`（390/1366/3840）通过；生产待部署验收。
- 生产（2026-12-17 验收通过）：`GET /zzz-wealth/overview` 200，`total_assets=130354.6 = assets 50 + investments 130304.6`，`net_worth=130354.6`，`data_quality=good`；管理员/ viewer 生产页面与仪表盘卡片回归通过。
- 前端页面（WFO-24，本地实现）：`Go-Frontend-Core` `820a309` 新增「财富总览」页面（路由 `/modules/zzz/wealth`，侧边栏配置迁移至 v6）与仪表盘财富总览卡片：主体筛选、总资产/总负债/净资产/流动资产/投资市值、资产流动性/账户类型/币种拆分与缺汇率提示、关联对账（ok/diff/missing）下钻、投资账户明细下钻、指标质量契约与推断详情、`data_quality`/warnings 展示；仪表盘卡片按 `wealth.read` 权限显隐；本地 `npm run typecheck`、`npm run build`（12.84s，1575 modules）通过；真实页面联调与权限显隐验收待网络恢复后执行。
