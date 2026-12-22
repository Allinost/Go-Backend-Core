# 资产配置与再平衡（WFO-25 后端）

> 代码：`zzz/rebalance`、`zzz/asset`（资产分类字段）
> 宿主：`zzz/asset`（作为资产管理子域挂载，不再注册独立顶层模块）
> 路由：`/api/v1/zzz-asset/rebalance`（原 `/api/v1/zzz-rebalance` 已移除）
> 迁移：`migrations/postgres/041_rebalance.sql`
> 权限：`rebalance.read`、`rebalance.create`、`rebalance.update`、`rebalance.delete`（editor 默认全量，viewer 仅只读；管理员通配权限可用）
> 目标：为资产账户/条目增加统一的资产配置分类字段，提供配置模型与目标权重模型，并实现再平衡工作表计算、草案保存与 CSV 导出（WFO-25 / WFO-26）。

---

## 1. 资产分类字段（WFO-25）

迁移 041 为资产账户与条目增加 `asset_class` 字段：

- `zzz_asset_account.asset_class VARCHAR(32) NOT NULL DEFAULT ''`
- `zzz_asset_item.asset_class VARCHAR(32) NOT NULL DEFAULT ''`

使用方式：

- 资产账户 `POST/PUT /api/v1/zzz-asset/accounts` 支持 `asset_class` 字段；条目 `POST/PUT /api/v1/zzz-asset/items` 同样支持。
- 服务层自动去空格转小写；留空表示按账户/条目类型推导默认分类（再平衡计算阶段使用）。
- 建议分类值：`cash`、`fixed_income`、`equity`、`etf`、`fund`、`real_estate`、`commodity`、`other`；投资分析标的 `zzz_ia_assets.asset_class` 已由 WFO-15 canonical 元数据提供，无需重复设置。
- 账户/条目查询与详情响应均返回 `asset_class`。

---

## 2. 配置模型与目标权重 API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/zzz-asset/rebalance/profiles?page=&page_size=&subject_id=&status=&keyword=` | `rebalance.read` | 分页列表，返回 `items/total/has_more/page/page_size`，每项含 `targets` |
| POST | `/api/v1/zzz-asset/rebalance/profiles` | `rebalance.create` | 创建配置模型 |
| GET | `/api/v1/zzz-asset/rebalance/profiles/:id` | `rebalance.read` | 配置模型详情（含目标权重） |
| PUT | `/api/v1/zzz-asset/rebalance/profiles/:id` | `rebalance.update` | 更新配置模型 |
| DELETE | `/api/v1/zzz-asset/rebalance/profiles/:id` | `rebalance.delete` | 软删除配置模型 |
| GET | `/api/v1/zzz-asset/rebalance/profiles/:id/targets` | `rebalance.read` | 返回 `{items:[target]}` |
| PUT | `/api/v1/zzz-asset/rebalance/profiles/:id/targets` | `rebalance.update` | 全量替换目标权重，返回配置模型详情 |
| GET | `/api/v1/zzz-asset/rebalance/profiles/:id/worksheet?as_of=` | `rebalance.read` | 计算并返回再平衡工作表（当前值/占比/目标/偏离/容忍/是否触发/买卖建议） |
| GET | `/api/v1/zzz-asset/rebalance/profiles/:id/worksheet.csv?as_of=` | `rebalance.read` | 导出工作表 CSV |
| POST | `/api/v1/zzz-asset/rebalance/profiles/:id/drafts` | `rebalance.update` | 按指定 `as_of` 计算并保存工作表草案（`{name, as_of}`） |
| GET | `/api/v1/zzz-asset/rebalance/profiles/:id/drafts` | `rebalance.read` | 查询配置模型的工作表草案列表 |
| GET | `/api/v1/zzz-asset/rebalance/drafts/:id` | `rebalance.read` | 查看单个工作表草案（含快照 `payload`） |
| DELETE | `/api/v1/zzz-asset/rebalance/drafts/:id` | `rebalance.update` | 删除工作表草案 |

### 2.1 配置模型字段

`CreateProfileReq` / `UpdateProfileReq`：

- `name`：名称（必填，≤120 字符）
- `subject_id`：关联财务主体（可选；更新传 `0` 清空）
- `currency`：估值币种，当前仅支持 `CNY`
- `drift_threshold_percent`：默认绝对权重偏离容忍阈值，单位百分点（0–100，默认 5，即 5%）
- `status`：`active` / `paused` / `archived`（默认 active）
- `note`：备注

### 2.2 目标权重字段与校验

`PUT /profiles/:id/targets` 请求体：

```json
{
  "items": [
    {"asset_class": "equity", "target_percent": 60, "tolerance_percent": 5},
    {"asset_class": "fixed_income", "target_percent": 30, "tolerance_percent": 0},
    {"asset_class": "cash", "target_percent": 10, "tolerance_percent": 0}
  ]
}
```

- `asset_class`：必填，去空格转小写，不可重复，≤32 字符
- `target_percent`：0–100，保留 4 位小数；同一模型所有分类合计必须等于 100%（容差 0.01%）
- `tolerance_percent`：0–100 百分点；`0` 表示使用模型默认 `drift_threshold_percent`
- 目标替换在事务内完成；模型删除为软删除，关联目标随删除不再对外可见

### 2.3 访问控制

- 管理员可访问全部配置模型。
- 非管理员仅可访问 `owner_user_id=当前用户` 或关联 `subject_id` 财务主体（主体所有者或成员）的配置模型。
- 创建/更新时绑定 `subject_id` 需主体存在且当前用户可访问。

---

## 3. 再平衡工作表与草案（WFO-26）

### 3.1 计算口径

`GET /profiles/:id/worksheet` 实时聚合（可选 `as_of=YYYY-MM-DD`，默认当日）：

- **`as_of` 语义（估值标签日）**：`as_of` 仅作为估值日期标签，写入响应 `as_of`、指标时间与草案记录；**不会按历史日期回放当时的行情/余额**，当前值始终按最新价格与当前余额计算。传入非当日日期时，响应 `warnings` 会追加说明且 `data_quality` 变为 `partial`；默认当日不追加该警告。

- 资产账户：仅计入 `include_in_assets=true` 且非费用/收入/信用卡/负债账户；关联到存在 IA 账户的包装账户不再计入，避免与 IA 持仓重复；资产分类优先取 `asset_class`，留空按账户类型推导（银行卡/现金/储值 -> `cash`，投资 -> `equity`，其他 -> `other`）。余额按 `zzz_asset_fx_rate` 折算 CNY，缺汇率跳过并告警。
- 独立资产条目：仅计入未挂账户、`include_in_assets=true` 且非 `renewal` 的条目；分类优先 `asset_class`，否则 `stored_value -> cash`、其他 `-> other`；金额按资产汇率折算。
- 投资分析持仓：按 `zzz_ia_assets.asset_class` 分类（空则按资产类型：stock->equity、etf->etf、fund->fund、deposit->cash、wealth->fixed_income），持仓价值按 `last_price` 回退 `avg_cost` 计算，并按 `zzz_ia_fx_rates` 折算 CNY。
- 投资分析现金：按账户现金净额（`deposit/transfer_in` 为正，其余为负）折算 CNY 后计入 `cash`。
- 按资产分类汇总后计算每行：
  - `current_percent = current_value / total_value × 100`
  - `deviation_percent = current_percent - target_percent`
  - 容忍阈值：目标分类 `tolerance_percent > 0` 时使用，否则使用模型 `drift_threshold_percent`
  - `breach = total_value > 0 且 |deviation_percent| > tolerance_percent`
  - `difference_value_cny = total_value × target_percent / 100 - current_value`
  - `action`：未触发为 `hold`；触发且 `difference>0` 为 `buy`，`difference<0` 为 `sell`；`trade_amount_cny` 在触发时为 `|difference|`，否则为 0。
- 返回 `metrics`（`total_value`、`breach_count`、`trade_total`）、`data_quality` 与 `warnings`（缺汇率、未设置目标权重、非当日 `as_of` 标签等）。

### 3.2 草案与 CSV

- `POST /profiles/:id/drafts`：按 `as_of` 计算工作表并将完整结果 JSON 存入 `zzz_rebalance_draft.payload`（JSONB 快照，后续行情变化不影响历史草案）；`name` 必填（≤120 字符），`as_of` 可空默认当日。`as_of` 同样仅为估值标签日：计算使用当前最新价格/余额，非当日时快照内保留对应 `warnings` 与 `as_of` 标签。
- `GET /profiles/:id/drafts`、`GET /drafts/:id`、`DELETE /drafts/:id`：草案按配置模型访问范围控制，删除为硬删除。
- `GET /profiles/:id/worksheet.csv`：UTF-8 CSV，列：

`asset_class,current_value_cny,current_percent,target_percent,deviation_percent,tolerance_percent,breach,difference_value_cny,action,trade_amount_cny`

### 3.3 迁移

`migrations/postgres/042_rebalance_draft.sql` 新增 `zzz_rebalance_draft`（profile、owner、name、as_of、payload、created_by、created_at 及索引）。

---

## 4. 测试状态

- 单元测试（`zzz/rebalance/rebalance_test.go`）：模型默认值与非法币种/阈值/状态校验、目标比例合计 100% 与重复分类校验、RBAC 权限播种（保留其他模块权限，viewer 只读，editor 全量）、工作表计算（去重关联 IA 包装账户、分类聚合、超阈值买卖建议、容忍区间 hold、缺汇率告警与 `partial` 指标质量、CSV 列与数值）全部通过；`go build ./...`、`go test -short ./zzz/rebalance`、`go test -short ./zzz/asset` 通过。
- PG 测试（`zzz/rebalance/rebalance_pg_test.go`）：`TestRebalanceProfilesAndTargetsPostgres`、`TestRebalanceWorksheetDraftPostgres` 覆盖配置模型 CRUD/目标替换/访问范围、工作表计算与 CSV、草案创建/列表/详情/删除及迁移 041 的 `asset_class` 列；2026-12-17 开发库应用迁移 041/042 后两个用例均通过（完整 `./zzz/rebalance` PG 包 106.9s；修正测试中 raw SQL 占位符为 `$1`）。本地真实页面回归 `/modules/zzz/rebalance`（390/1366/3840）通过；生产待部署验收。
- 生产（2026-12-17 验收通过）：数据库 applied=44，`/zzz-asset/rebalance/profiles` 200；使用 `UATPROD-20261217-1282` 配置模型完成创建→目标 60/40→工作表（3 行、total_value_cny=140354.6）→CSV→草案保存/列表/详情→删除草案与配置，清理残留 0；管理员/viewer 生产页面回归通过，viewer 仅只读且写接口 403。
- 前端页面（WFO-27，本地实现）：`Go-Frontend-Core` `547f7eb` 新增「资产再平衡」三步工作区（路由 `/modules/zzz/rebalance`，侧边栏配置迁移至 v8）：步骤1 配置模型列表/筛选/分页与 CRUD；步骤2 目标权重编辑（资产分类/目标比例/容忍阈值、合计 100% 校验）；步骤3 工作表（`as_of` 计算、总资产/触发数/建议交易总额/数据质量与警告、偏离/触发/买卖建议表、CSV 导出）与草案（保存、列表、详情快照、删除）；按 `rebalance.*` 权限控制操作；本地 `npm run typecheck`、`npm run build`（13.82s，1590 modules）通过；真实页面联调与权限验收待网络恢复后执行。
