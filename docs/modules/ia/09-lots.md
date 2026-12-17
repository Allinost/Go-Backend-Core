# IA 成本批次（FIFO Lot）与回填（WFO-17）

> 迁移：`migrations/postgres/038_ia_lot.sql`（环境库已占用 036/037 并行迁移，本迁移顺延为 038）
> 代码：`zzz/ia/lot_model.go`、`lot_repository.go`、`lot_service.go`、`lot_handler.go`；`service.go` replay 引擎
> 目标：新增 `zzz_ia_lot` 表，FIFO/LIFO/HIFO 重放生成开仓/平仓批次并保存剩余份额/成本/已实现收益；提供批次法账户回填与校验。WFO-18 进一步支持 LIFO/HIFO/WAC、拆股/送转/DRIP 与账户间证券转移，见 [10-cost-methods-and-transfer.md](10-cost-methods-and-transfer.md)。

---

## 1. 数据表 `zzz_ia_lot`

| 字段 | 说明 |
|---|---|
| `account_id` / `asset_id` / `open_transaction_id` / `method` | 账户、标的、开仓交易 ID、成本法 |
| `status` | `open`（未平仓）/ `closed`（已平仓） |
| `currency` | 标的币种 |
| `original_shares` / `remaining_shares` | 原始份额 / 剩余份额 |
| `unit_cost` | 单位成本（含买入费用分摊） |
| `original_cost` / `remaining_cost` | 原始成本 / 剩余成本 |
| `realized_pnl` | 该批次累计已实现净收益（按份额分摊卖出手续费/税） |
| `opened_at` / `closed_at` | 开仓日期 / 全部平仓日期 |
| `created_at` / `updated_at` | 审计时间 |

唯一索引：`(account_id, asset_id, open_transaction_id, method)`；普通索引覆盖账户/标的状态与成本法状态。

---

## 2. 重放引擎与接口

重放规则（`replay`）：

- `FIFO`：`buy` / `rights_issue` 生成批次（`unit_cost=(amount+fee)/shares`，`original_cost=amount+fee`）；`dividend_reinvest` 生成零费批次（`original_cost=amount`）；`sell` 按批次 FIFO 消耗，累计批次 `realized_pnl += use × (卖出均价 - 批次单位成本 - 卖出费用税费/卖出份额)`；剩余份额为 0 置 `closed` 并记录 `closed_at`。
- 重放后按账户/标的删除并重建 `zzz_ia_lot`（`ReplaceLots` 事务），同时仍重建 `zzz_ia_realized_pnl`、`zzz_ia_positions` 与卖出交易结果，保持幂等。
- 非 FIFO（当前 `wa`）：不生成批次并清理该账户/标的旧批次记录；成本法后续切换由重放刷新。

新增 API（`/api/v1/zzz-ia`）：

| 方法 | 路径 | 参数/响应 |
|---|---|---|
| GET | `/lots?account_id=&asset_id=&method=&status=&page=&page_size=` | 返回 `{items,has_more,total,page,page_size,summary}`；`items[]` 额外带 `account_name/asset_code/asset_name`（LEFT JOIN 账户与标的）；`summary` 按当前筛选条件统计未平/已平批次数量、未平份额、未平成本、累计已实现净收益 |
| POST | `/tasks/backfill-lots` | 遍历全部 `cost_method=fifo` 账户并按确认流水重放，返回 `{accounts_processed,assets_processed,lots,validated,errors}`；同时校验 FIFO 持仓 `shares/cost_amount` 与未平仓批次 `remaining_shares/remaining_cost` 合计一致 |

回填校验失败会写入 `errors` 且 `validated=false`（例如送转股等特殊公司行为尚未纳入批次模型）；不自动修改业务流水。

---

## 3. 测试状态（2026-12-17）

- 已通过：`go test -short ./zzz/ia`、`go build ./...`。
- 已通过（PG）：`TestFIFOLotsAndBackfillPostgres`（FIFO 两次买入 100@10/100@20，卖出 150@30；校验 2 个批次、1 open/1 closed、未平份额 50、未平成本 1000、累计已实现 2500；校验 `BackfillLots` validated=true 且重放幂等），2026-12-17 执行通过 58.06s。
- 开发库结构检查：`gobackendcore._migrations` 已应用至 38，其中 036_ia_account_fee_rates.sql、037_ia_position_import_and_cash_link.sql 为环境并行迁移，本任务迁移顺延为 038_ia_lot.sql 并已成功应用；`zzz_ia_lot` 表已创建。
- 生产状态：通过管理 API 检查，生产已有并行 036/037 对应结构，但 `zzz_ia_lot` 尚不存在；038 迁移、`POST /zzz-ia/tasks/backfill-lots` 回填与 `GET /zzz-ia/lots` 验收待按生产更新手册执行。
- 前端成本批次 Tab（WFO-19）：`Go-Frontend-Core` 新增 `src/views/modules/zzz/ia/views/LotsView.vue`、类型/API 封装与 IA 导航入口；支持账户/成本法/状态筛选、批次汇总卡片、明细分页与管理员回填按钮；本地 `npm run typecheck`、`npm run build`（10.32s）通过；真实页面操作回归待网络恢复后与生产/开发库联调验证。
