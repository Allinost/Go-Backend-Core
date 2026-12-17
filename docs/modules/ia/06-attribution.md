# IA 绩效归因与多币种 FX 拆分（attribution）

> 接口：`GET /api/v1/zzz-ia/analytics/attribution`
> 代码：`zzz/ia/attribution.go`、`attribution_model.go`、`attribution_repository.go`
> 契约：`internal/pkg/dataquality`（`value/data_quality/warnings/na_reason/as_of/method`）
> 目标：把期间资产变化拆成投入/取出、分红、已实现、未实现、FX、fees、taxes、residual，并显式校验残差。

---

## 1. 请求与响应

请求参数（与 `/analytics/returns` 一致）：

- `account_id`：可选，空=全局口径
- `start` / `end`：`YYYY-MM-DD`；结束默认今天，开始默认回溯一年

响应核心字段：

| 字段 | 说明 |
|---|---|
| `start_value_cny` / `end_value_cny` | 复用的区间收益起止资产值（CNY，快照或实时估值） |
| `deposits_cny` / `withdrawals_cny` | 期间投入（入金）/取出（出金）正数金额，期末汇率折算 CNY |
| `transfers_net_cny` | 期间账户划转净额（转入-转出） |
| `net_external_flow_cny` | `deposits - withdrawals + transfers_net` |
| `total_pnl_cny` | `end_value_cny - start_value_cny - net_external_flow_cny` |
| `components.dividends` | 期间确认的现金分红税前金额（CNY） |
| `components.realized` | 期间已实现收益 `gross_pnl`（未扣卖出手续费与税） |
| `components.unrealized` | 未实现/其他市值变动（含价格变化、利息、费用资本化与未单列项目） |
| `components.fx` | 多币种期初敞口汇率变动影响 |
| `components.fees` | 期间交易费用 + 独立费用（负数） |
| `components.taxes` | 期间交易税费/红利税（负数） |
| `components.residual` | 总损益与各分项之和的残差 |
| `currencies[]` | 每个币种的期初/期末敞口（原币）、汇率、本地损益、各分项 CNY 与 FX 影响 |
| `metrics` | 每个指标/分项的 `MetricResult`（keys：`total_pnl/deposits/withdrawals/transfers_net/net_external_flow/dividends/realized/unrealized/fx/fees/taxes/residual`） |
| `residual_tolerance_cny` / `residual_exceeded` | 残差容差 `max(1, 0.1% × 期初资产)` 与是否超容差 |
| `data_quality` / `warnings` / `as_of` / `method` | 整体质量、警告、截止日与归因方法 |

所有分项满足：`dividends + realized + unrealized + fx + fees + taxes + residual = total_pnl_cny`。

---

## 2. 计算方法

1. **总损益**：复用 `ReturnsAnalytics` 的起止 CNY 资产值与区间外部资金流；归因自己的外部资金流按 `deposits - withdrawals + net_transfers` 计算（划转计入净额，单账户口径更符合经济实质；全局口径下划转自然抵消）。
2. **分币种敞口**：期初/期末持仓敞口取快照 `by_currency` 原币市值；现金敞口由 `zzz_ia_cash_flows` 按币种在期初前/期间累计还原（与 `CashBalances` 同口径）。缺少快照或分币种持仓时按 0/当前持仓估算并写入警告。
3. **本地损益与 FX**：
   - `local_gain = end_exposure_local - start_exposure_local - net_flow_local`
   - `fx_impact_cny = start_exposure_local × (end_fx - start_fx)`
   - 汇率来自 `zzz_ia_fx_rates` 截至敞口日期的最近记录，兼容 `CNY->USD` 与 `USD->CNY` 两种历史键（均按 1 单位外币折 CNY 使用）。
   - 缺期末汇率回退期初汇率；缺期初汇率使 FX 影响按 0；均记录警告并标记 `partial`。
4. **本地分项**：
   - `dividends`：期间确认交易 `dividend_cash` 的税前金额（不含红利税，税在 `taxes`）。
   - `realized`：期间 `zzz_ia_realized_pnl.gross_pnl`（卖出手续费、税不重复扣，分别在 `fees`、`taxes`）。
   - `fees`：期间交易内 `fee` + 期间独立费用 `zzz_ia_fees.amount`（负数）。
   - `taxes`：期间交易 `tax`（含红利税、卖出税等，负数）。
   - `unrealized`：`local_gain - dividends - realized + fees + taxes`，按期末汇率折算；为本地损益扣除已单列分项后的余额，包含价格变动、利息、费用资本化等。
   - 各本地分项按期末汇率折算 CNY；`gain_cny = local_gain × end_fx + fx_impact_cny`。
5. **残差**：`residual = total_pnl - (dividends + realized + unrealized + fx + fees + taxes)`。`|residual| > max(1, 0.1% × |start_value|)` 时 `residual_exceeded=true`，`residual` 与 `total_pnl` 指标标记 `partial`，并附原因警告。

---

## 3. 数据质量与解释

- `good`：快照、汇率与期间台账完整，残差在容差内。
- `partial`：存在起始/结束快照缺失、缺少分币种持仓、缺少汇率、持仓缺少最新价、期间划转或残差超容差；对应警告写入 `warnings` 与相关 `metrics[key].warnings`。
- `stale`/`unavailable`：预留给后续引入更严格时效/完全缺失数据场景；当前缺少汇率采用回退值并标记 `partial`，不会静默把异常藏为 0。
- `currencies[]` 提供每个币种的敞口、汇率和分项贡献，可用于前端解释面板与下钻；`metrics` 可直接映射统一指标卡片。

### 已知口径限制

- 起始/结束敞口依赖组合快照 `by_currency` 与现金流还原；若期间没有快照，起始敞口按 0 处理并标记 `partial`，归因结果仅作参考。
- 现金模型沿现有 IA `CashBalances` 口径（现金流累计，不含交易买卖引起的现金变化），因此 `unrealized` 可能包含现金模型与交易台账之间的口径差；残差校验会显式暴露与总损益不一致。
- FX 影响按期初敞口 × 汇率变化估算，未拆分期间新增敞口的日内汇率影响。
- 不包含未实现汇兑对成本基数的逐笔重估；后续可在统一行情/FX 服务和 LOT 成本批次落地后细化。

---

## 4. 测试状态（2026-12-16）

- 已通过：`go test -short ./zzz/ia`、`go build ./...`。
  - CNY 分项恒等式、USD 敞口 FX 拆分（本地损益 10、FX 50、折 CNY 125）；
  - `CNY->USD` 与 `USD->CNY` 键兼容、CNY 恒为 1、未知币种缺汇率；
  - 缺期末/期初汇率回退警告与 `fallback` 标记；
  - 残差容差 `max(1, 0.1%)`。
- PG 端到端：2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`）399.2s 全通过；2026-12-17 网络恢复后开发库应用迁移 039–044，`./zzz/ia` 完整 PG 套件 567.0s 通过。
- 缺陷修复（2026-12-17 真实页面回归发现）：`LatestFullSnapshotBefore` 对 JSONB 字段 `by_type/by_currency` 使用 `COALESCE(col, '')` 会在历史快照为 NULL 时触发 `invalid input syntax for type json`，归因接口返回 500；已改为 `COALESCE(by_type::text, '')` / `COALESCE(by_currency::text, '')`，新增 `TestAttributionLatestFullSnapshotNullJSONBPostgres`（53.0s 通过）；本地页面回归 `/modules/zzz/ia?tab=performance&sub=attribution` 在 390/1366/3840 视口无控制台/接口错误。生产已部署最新版并验收：`GET /zzz-ia/analytics/attribution` 200，`data_quality=partial`、分项+残差与 `total_pnl_cny=117931.4` 差值 0、`residual_exceeded=true`；管理员生产页面回归通过；状态记录在 `docs/testing/finance-uat/README.md` 与 `docs/plans/wf-opt-prod-acceptance-2026-12-17.md`。
- 前端解释面板（本地实现）：`Go-Frontend-Core` 在「收益与风险」新增「绩效归因」Tab（`AttributionView.vue`，支持账户/日期区间筛选）：展示数据质量/区间/口径、期初/期末资产、净外部资金流（投入/取出/划转净额）、总损益、残差容差与超限标识、分项卡片及恒等式校验、分币种敞口/本地损益/汇率/FX 与各分项 CNY 明细表、指标质量契约（warnings/na_reason/method）；IA 旧链接 `?tab=attribution` 兼容映射到 `performance/attribution`；本地 `npm run typecheck`、`npm run build`（15.44s，1593 modules）通过；真实页面联调待网络恢复后执行。
