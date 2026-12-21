# IA 导入待复核队列（CSV/券商导入）

> 迁移：`migrations/postgres/034_ia_import_review.sql`
> 代码：`zzz/ia/import_review.go`、`import_review_repository.go`、`import_review_handler.go`、`import_review_model.go`
> 目标：CSV/券商 JSON 导入不再因单行错误整批丢失；保存批次、原始行、规范化解析结果、告警与复核状态，提供待复核列表、确认、忽略与修正重导。

---

## 1. 流程变化与兼容性

- 结构性问题（CSV 语法错误、缺少必需表头、数据为空）仍直接返回参数错误。
- 数据行问题（日期/数字/未知交易类型解析错误、缺标的且未开 `auto_create`、写入失败等）不再中断整个批次：
  - 有效行继续导入并落账；
  - 问题行保存到 `zzz_ia_import_row`，状态 `needs_review`，批次状态 `pending_review`；
  - 导入响应新增 `batch_id` 与 `pending_review`，原有 `total_rows/created/duplicates/failed/assets_added/errors` 保留；
  - `failed` 统计失败/待复核行数，`errors` 保留行级错误文本（含行号）。
- 重复交易行仍计入 `duplicates`，并保存为 `duplicate` 行（附重复警告）便于追溯。
- 自动创建标的（`auto_create=true`）的选项保存在批次，复核确认/修正重导沿用该批次选项。

---

## 2. 数据表

`zzz_ia_import_batch`：一次导入的批次与统计。

| 字段 | 说明 |
|---|---|
| `id` / `account_id` / `source` / `filename` | 批次、账户、来源（`csv`/`statement`/`json`）与文件名 |
| `status` | `pending_review`（仍有待复核行）/ `completed` |
| `auto_create` / `default_type` | 批次导入选项，供复核确认/重导复用 |
| `total_rows` / `imported_rows` / `duplicate_rows` / `pending_review_rows` / `confirmed_rows` / `ignored_rows` | 统计（由行状态聚合刷新） |
| `created_by` / `created_at` / `updated_at` | 审计信息 |

`zzz_ia_import_row`：逐行原始数据、解析结果与复核状态。

| 字段 | 说明 |
|---|---|
| `batch_id` / `line_no` | 批次与原始行号（CSV 含表头的文件行号；JSON 为数组序号） |
| `status` | `needs_review` / `imported` / `duplicate` / `confirmed` / `ignored` |
| `raw_row` / `raw_line` | 原始 CSV 列键值、原始 CSV 行文本或 JSON 原始对象 |
| `parsed` | 规范化后的 `ImportTransactionItem`（可编辑后修正重导） |
| `warnings` / `errors` | JSON 字符串数组：重复/重放警告、解析/确认错误 |
| `transaction_id` / `asset_id` | 成功落账后的交易与标的 ID |
| `reviewed_by` / `reviewed_at` / `review_note` | 复核操作人、时间与备注 |

---

## 3. API（模块前缀 `/api/v1/zzz-ia`）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/import/review/batches?status=&account_id=&page=&page_size=` | 批次列表（按 id 倒序） |
| GET | `/import/review/batches/:id` | 批次详情与统计 |
| GET | `/import/review/rows?batch_id=&status=&account_id=&page=&page_size=` | 待复核行列表；`status` 缺省为 `needs_review`，传 `all` 可查看全部状态 |
| GET | `/import/review/rows/:id` | 单行详情（原始行/解析结果/告警/错误/关联交易） |
| POST | `/import/review/rows/:id/confirm` | 确认导入待复核行；body 可选 `{ "note": "" }`；重复交易标记 `duplicate` 不重复写入 |
| POST | `/import/review/rows/:id/ignore` | 忽略待复核行；body 可选 `{ "note": "" }` |
| POST | `/import/review/rows/:id/reimport` | 提交修正后的 `ImportTransactionItem`，页面重新解析并尝试导入 |
| POST | `/import/review/batch` | 批量确认/忽略待复核行；body `{ "ids": [1,2], "action": "confirm", "note": "" }`（`action` 支持 `confirm`/`ignore`，单次最多 200 行，重复 ID 去重） |
| GET | `/import/review/export.csv?batch_id=&status=&account_id=` | 按当前筛选导出复核行 CSV（缺省 `status=needs_review`，`all` 全部；最多 5000 行；危险公式前缀字符自动加单引号转义） |

修正重导请求体字段（与既有 JSON 导入一致）：

```json
{
  "trade_date": "2026-08-03",
  "trade_type": "buy",
  "code": "600519",
  "market": "CN-SH",
  "name": "贵州茅台",
  "asset_type": "stock",
  "shares": 10,
  "price": 1500,
  "fee": 2,
  "tax": 0,
  "amount": 0,
  "settle_date": "2026-08-04",
  "remark": ""
}
```

行为细节：

- `confirm` / `reimport` 成功创建交易后行状态为 `confirmed`，记录 `transaction_id`、`asset_id`、`reviewed_by/at`，并调用持仓重放；若重放失败仍保留交易并写入警告。
- `confirm` / `reimport` / `ignore` 在事务内执行：先对导入行 `SELECT ... FOR UPDATE` 锁定并锁定所属批次，再在同一事务内完成查重、建交易（必要时创建标的）、更新行与刷新批次统计后提交；提交后执行持仓重放。查重键增加事务级 advisory lock，避免不同导入行并发确认同一交易时重复入账；状态检查基于锁后最新行状态，已确认行确认幂等。
- `confirm` 若发现同一交易元组已存在：行状态改为 `duplicate`，追加重复警告（命中已有交易 ID、成交日与原备注摘要），不重复写入。常规交易查重键为 账户+标的+类型+成交日+份额+价格；零份额且零价格（如 `dividend_cash`/`interest`）改按金额纳入查重，避免同账户同标的同日两笔不同金额股息/利息被误判重复。
- `reimport` 解析失败时保留提交的修正内容在 `parsed`、更新 `errors` 并返回参数错误；成功/重复/失败都会刷新批次统计。
- `ignore` 仅允许 `needs_review` 行；`confirm` 仅允许 `needs_review`（已确认行幂等返回）；`reimport` 允许 `needs_review` 或 `ignored` 行；非法状态返回冲突。
- 批量复核逐行复用单行确认/忽略逻辑，单行失败不阻断其他行，返回 `{action,total,succeeded,failed,items:[{id,ok,status,message,row?}]}`；重复交易确认的 `message` 明确提示未新增流水（并附已有交易 ID/成交日）。
- 批次状态在每次行变更后按行状态重新聚合：仍有 `needs_review` → `pending_review`，否则 `completed`。
- 复核接口错误映射：批次/行不存在 → 404；状态冲突 → 409；参数/解析/缺标的/写入失败等 → 400 或既有业务错误映射。

---

## 4. 测试状态（2026-12-16）

- 已通过：`go test -short ./zzz/ia`、`go build ./...`。
  - 宽松 CSV 解析：有效行、坏日期、未知类型、非法数字保留原始行并给出 `ParseErr`；非成交流水（银证转账）仍跳过；表头错误仍直接失败；
  - JSON 行级宽松解析与非成交流水跳过；
  - 规范化：中文交易类型别名、市场推断、日期/结算日归一化、金额补算；
  - 复核错误码与消息。
- 已通过（2026-12-16 网络恢复后，随 `./zzz/ia` PG 套件 `-p 1` 执行 399.2s 全通过）：`TestImportReviewQueuePostgres` 覆盖导入批次/重复/坏日期/缺标的行、待复核列表、修正重导成功、缺标的确认失败、忽略与批次统计刷新。
- 尚未部署生产，未执行生产接口与前端待复核页面验收；前端页面本地实现见下条，真实页面回归待网络恢复。
- 前端导入待复核页签（WFO-13，本地实现）：`Go-Frontend-Core` `631c348` 新增 `ImportReviewView.vue`、类型/API 封装，并在「数据与任务」增加「导入待复核」Tab（`review` 路由兼容）。页面覆盖批次列表/账户与状态筛选/分页、复核明细（按批次、状态、账户筛选，展示解析字段、错误/警告、复核信息）、确认导入/忽略（带备注）/修正重导（编辑解析字段后提交），以及确认导入后按后端返回的 `duplicate` 提示；`ImportView` 导入结果补充 `batch_id/pending_review` 展示与「去复核」跳转。本地 `npm run typecheck`、`npm run build`（12.31s，1567 modules）通过；真实页面操作与生产/开发库联调验收待网络恢复后执行。
- 2026-12-21 批量复核增强：新增 `POST /import/review/batch` 与 `GET /import/review/export.csv`；IA MCP 动作新增 `ia.import.review.batches/rows/row.get/confirm/ignore/reimport/batch/export`（共 8 个）；前端复核明细增加复选框、全选/清空与「批量确认导入/批量忽略」与「导出 CSV」，结果汇总展示并刷新批次/行；新增 Swagger 注释与 `TestBatchReviewImportRowsValidation`、`TestBuildImportReviewCSV`（无 DB 校验用例）。全仓短测与前端 typecheck/build 通过；PG/真实页面待网络恢复后回归。
- 2026-12-21 原子性与零份额查重：`ConfirmImportRow`/`ReimportImportRow`/`IgnoreImportRow` 改为事务内 `FOR UPDATE` 锁定导入行与批次，查重/建交易/更新行/批次统计原子提交；查重键增加事务级 advisory lock 防跨行并发重复入账；零份额零价格交易（现金股息/利息）查重纳入金额。新增 `TestImportReviewAtomicConfirmAndDedupPostgres`（同金额重复/不同金额股息、幂等确认、修正重导、同行并发确认、跨行并发同元组）与 `TestDuplicateTransactionWarning` 断言；`go test -short ./zzz/ia` 及本地 PG 相关用例通过。
