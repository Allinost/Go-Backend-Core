# IA 成本法扩展、公司行动与账户转移（WFO-18）

> 迁移：`migrations/postgres/039_ia_transfer.sql`（交易流水增加 `counter_account_id` / `transfer_group_id`，用于账户间证券转移配对）
> 代码：`zzz/ia/service.go`（重放引擎）、`zzz/ia/model.go`、`zzz/ia/repository.go`、`zzz/ia/transfer_service.go`、`zzz/ia/transfer_handler.go`、`zzz/ia/module.go`
> 关联：`docs/modules/ia/09-lots.md`（成本批次表与回填校验）

---

## 1. 成本核算方法

账户 `cost_method` 支持：

| 成本法 | 说明 | 卖出/转出消耗顺序 | 是否生成 `zzz_ia_lot` |
|---|---|---|---|
| `wa` | 加权平均（兼容别名） | 按当前平均成本结转 | 否 |
| `wac` | 加权平均成本法 | 按当前平均成本结转 | 否 |
| `fifo` | 先进先出 | 最早开仓批次优先 | 是 |
| `lifo` | 后进先出 | 最新开仓批次优先 | 是 |
| `hifo` | 最高成本优先 | 单位成本最高批次优先；同成本按最早开仓 | 是 |

- 账户成本法切换时 `UpdateAccount` 自动调用 `ReplayAccountAll` 重建持仓、已实现收益与批次。
- `GET /api/v1/zzz-ia/lots` 可按 `method=fifo|lifo|hifo` 过滤；`POST /api/v1/zzz-ia/tasks/backfill-lots` 会遍历全部批次法账户（fifo/lifo/hifo）重放并校验持仓与未平仓批次合计一致。
- `zzz_ia_realized_pnl.method` 与卖出流水 `method` 记录结算时账户成本法。

---

## 2. 公司行动

重放引擎按确认流水时间顺序处理：

| 交易类型 | 请求参数 | 重放处理 |
|---|---|---|
| `dividend_reinvest`（DRIP） | `shares`、`price` | 视为零费买入：份额增加、成本增加 `shares × price`；批次法生成新批次（开仓日期为再投日期）。 |
| `bonus_shares`（送股/转增/基金折算） | `shares` = 新增份额 | 份额增加、总成本不变；批次法按比例 `(原份额 + 新增份额) / 原份额` 同步调整所有未平仓批次份额与原始份额，单位成本反向缩放，总成本不变。无历史持仓时以零成本建批。 |
| `stock_split`（拆股/并股） | `shares` = 拆股比例（每 1 股折算后的股数，如 1 拆 2 填 `2`，2 并 1 填 `0.5`） | 比例需大于 0 且不等于 1；份额按比例缩放、总成本不变；批次法同步等比例调整未平仓批次份额与单位成本。拆股前无持仓时报错。 |

- 送转/拆股/DRIP 仅适用于股票、ETF、基金（资产类型兼容性校验同分红）。
- 拆股/送转后，批次合计份额与成本仍与持仓一致，可通过 `POST /zzz-ia/tasks/backfill-lots` 校验。

---

## 3. 账户间证券转移

新增接口：

```http
POST /api/v1/zzz-ia/transfers
Content-Type: application/json

{
  "from_account_id": "转出账户ID",
  "to_account_id": "转入账户ID",
  "asset_id": "标的ID",
  "shares": 150,
  "trade_at": "2026-12-17 10:00:00",
  "remark": "账户迁移"
}
```

处理规则：

- 生成两条已确认流水，共享同一 `transfer_group_id`：
  - 源账户 `trade_type=transfer_out`、`counter_account_id=转入账户`；
  - 目标账户 `trade_type=transfer_in`、`counter_account_id=转出账户`。
- 转出按源账户成本法结转成本（`wa/wac` 用平均成本；`fifo/lifo/hifo` 按对应批次消耗顺序计算），不产生已实现收益、不计费税。
- 结转成本写入转出/转入流水 `amount` 与单位成本 `price`；转入账户按该成本增加持仓，批次法生成一个以转入流水为开仓交易的批次（开仓日期为转移日期）。
- 校验：转出/转入账户不得相同；源账户可用份额需足够；两端流水的份额与结转成本一致。
- 重放异常时自动删除配对流水并重放恢复两端原状态。
- `DELETE /api/v1/zzz-ia/transactions/:id` 删除任一转移流水时，会配对删除同一 `transfer_group_id` 的两条流水并重放两端账户；若重放失败会恢复配对流水。
- 响应 `data`：`{transfer_group_id, carried_cost, out, in}`。

---

## 4. 测试状态

- 已新增单元测试（`zzz/ia/lot_methods_test.go`）：FIFO/LIFO/HIFO 批次消耗顺序与同成本稳定性、拆股调整后总成本不变、成本法白名单。
- 已新增 PG 测试（`zzz/ia/lot_methods_pg_test.go`）：`TestCostMethodsCorporateActionsTransferPostgres`，覆盖：
  - FIFO/LIFO/HIFO/WAC 同一组买卖流水的已实现收益、剩余持仓成本/均价与批次汇总差异；
  - DRIP + 送转 + 1 拆 2 后的持仓份额/成本与 FIFO 卖出收益、批次合计一致；
  - 账户间证券转移的结转成本、无已实现收益、两端持仓与批次一致、转入后卖出收益；
  - 全量批次回填校验通过且幂等；
  - 删除转移流水时配对删除并恢复两端持仓。
- 2026-12-17 开发库已应用 039，`TestCostMethodsCorporateActionsTransferPostgres` 与 FIFO 回归通过（170.3s），完整 `./zzz/ia` PG 套件 567.0s 通过；生产已运行最新版本且数据库 applied=44（039 生效）；生产 IA 成本法/转移写入验收未执行（PG 已覆盖），见生产验收记录。
