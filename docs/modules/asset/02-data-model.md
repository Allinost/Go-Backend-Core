# asset 数据模型（M0-01）

> 迁移：`migrations/postgres/020_fin_subject.sql`（已应用到开发库）；生产 schema 为 `public`。
> 金额：既有表 `NUMERIC(20,4)`，Go 侧旧模型仍为 float64；M0-02 新 journal 改用 decimal/string。

## 1. 财务主体

### zzz_fin_subject

| 字段 | 类型 | 说明 |
|---|---|---|
| id | bigint PK | 主体 ID |
| name | varchar(128) | 名称 |
| subject_type | varchar(16) | person / family / org |
| parent_id | bigint FK | 父主体，树形结构 |
| owner_user_id | bigint | 所有者用户 |
| currency | varchar(8) | 默认 CNY |
| include_in_stats | boolean | 是否计入统计 |
| sort_order / status / note | — | 展示与状态 |
| deleted / deleted_at | — | 软删除 |

### zzz_fin_subject_member

`subject_id + user_id` 唯一，`role` 为 `owner|editor|viewer`。

### zzz_asset_account_share

账户级共享：`account_id + subject_id` 唯一，`permission=read|write`，可设 `expire_at`。

## 2. 账户扩展（zzz_asset_account）

新增：

| 字段 | 说明 |
|---|---|
| subject_id | 所属财务主体 |
| ownership | own / joint / managed / third_party |
| include_in_stats | 账户级统计开关 |
| share_scope | private / household / custom |
| linked_account_id | 资金链去重，指向主账户 |
| bill_currency | 信用卡账单币种 |

## 3. 期初表

`zzz_fin_opening`：`account_id + as_of` 唯一，记录期初余额、币种、生成的 `journal_id`。M0-02 使用 `2027-01-01` 作为业务上线期初日。

## 4. 统计口径

`Countable(account, subject, scope)` 是唯一实现：

- `managed / third_party`：仅 `include_managed` 视图可见，普通视图恒不计。
- `account.include_in_stats=false`：不计。
- `subject.include_in_stats=false`：除 `include_hidden` 外不计。
- `ownership=joint`：只进 `family`，不进 `person`。

## 5. 索引

- `idx_fin_subject_parent`（`WHERE deleted=false`）
- `idx_fin_subject_owner`（`WHERE deleted=false`）
- `idx_asset_account_subject`（`WHERE deleted=false`）
- `idx_asset_account_linked`
- `uq_fin_subject_member` / `uq_asset_account_share`
