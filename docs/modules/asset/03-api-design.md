# asset API（M0-01）

> 路由前缀：`/api/v1/zzz-asset` ｜ 鉴权：登录中间件 + `asset.*` 权限。
> 金额：既有接口仍兼容 float；M0-02 新增 journal 接口使用 string。

## 1. 财务主体

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/subjects` | `asset.subject:read` | 主体列表 |
| POST | `/subjects` | `asset.subject:create` | 新建主体 |
| GET | `/subjects/:id` | `asset.subject:read` | 主体详情 |
| PUT | `/subjects/:id` | `asset.subject:update` | 更新主体 |
| DELETE | `/subjects/:id` | `asset.subject:delete` | 删除主体（有子主体/账户时拒绝） |
| GET | `/subjects/:id/members` | `asset.subject:read` | 成员列表 |
| POST | `/subjects/:id/members` | `asset.subject:update` | 添加/更新成员角色 |
| DELETE | `/subjects/:id/members/:user_id` | `asset.subject:update` | 移除成员 |

主体请求字段：`name`、`subject_type`、`parent_id`、`owner_user_id`、`currency`、`include_in_stats`、`sort_order`、`status`、`note`。

## 2. 账户共享

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/accounts/:id/shares` | `asset.share:read` | 共享列表 |
| POST | `/accounts/:id/shares` | `asset.share:create` | 新增共享 |
| DELETE | `/accounts/:id/shares/:subject_id` | `asset.share:delete` | 移除共享 |

请求字段：`subject_id`、`permission(read|write)`、`expire_at`（可选）。

## 3. 总览视图

`GET /overview?scope=&subject_id=`

- 不传 `scope`：保持旧行为，统计所有 `include_in_assets` 账户。
- `scope=person`：主体本人 own 账户，不含 joint/managed。
- `scope=family`：主体子树内可计数账户，含 joint，不含 managed。
- `scope=include_managed`：家庭视图 + managed/third_party 账户。
- `scope=include_hidden`：包含 `subject.include_in_stats=false` 的主体，标记为未计入。

## 4. 复式记账（M0-02）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/journals` | `asset.journal:read` | 凭证分页，支持 subject/type/from/to |
| POST | `/journals` | `asset.journal:create` | 创建凭证，金额 string |
| GET | `/journals/:id` | `asset.journal:read` | 凭证详情含分录 |
| DELETE | `/journals/:id` | `asset.journal:delete` | 删除到回收站 |
| POST | `/journals/transfer` | `asset.journal:create` | 账户互转，支持跨币种 |
| POST | `/journals/:id/refund` | `asset.journal:create` | 反向冲销退款 |
| GET | `/journals/reconciliation` | `asset.journal:read` | `balance` 与分录合计差异 |
| GET | `/journals/bills/monthly` | `asset.journal:read` | 复式月度账单 |
| GET | `/journals/trash` | `asset.trash:read` | 回收站 |
| POST | `/journals/trash/:id/restore` | `asset.trash:delete` | 恢复 |
| POST | `/journals/trash/purge` | `asset.trash:delete` | 清理过期 |

创建凭证请求：

```json
{
  "entry_type": "expense",
  "occurred_at": "2027-01-02",
  "source": "manual",
  "external_id": "expense-20270102-1",
  "postings": [
    { "account_id": 1, "amount": "-100.00", "currency": "CNY" },
    { "account_id": 2, "amount": "100.00", "currency": "CNY", "category_id": 3 }
  ]
}
```

- `amount`/`amount_cny` 必须为字符串；同币种校验 `SUM(amount)=0`，跨币种校验 `SUM(amount_cny)=0`。
- 外币分录未传 `amount_cny` 时按交易日汇率自动折算；缺汇率返回 44018。
- `source+external_id` 已存在时直接返回原凭证，不重复记账。

## 4.1 账户增强（M0-03）

`POST /accounts`、`PUT /accounts/:id` 新增可选字段：

| 字段 | 说明 |
|---|---|
| subject_id | 所属财务主体；更新传 0 可清除 |
| ownership | own/joint/managed/third_party |
| include_in_stats | 账户级统计开关 |
| share_scope | private/household/custom |
| linked_account_id | 资金链主账户；更新传 0 可清除 |
| bill_currency | 信用卡账单币种，默认账户币种 |

校验：

- `ownership`、`share_scope` 非法返回 44006。
- `subject_id` 不存在返回 44009。
- `linked_account_id` 不存在返回 44003，形成环返回 44022。
- 费用/收入科目强制 `include_in_assets=false`、`include_in_stats=false`。
- 账户列表/详情/共享路由启用主体鉴权：管理员放行；账户无主体或主体无成员时兼容放行；主体有成员后按 owner/editor/viewer 与共享权限控制。

## 4.2 汇率同步（M0-03）

`POST /fx-rates/sync`，权限 `asset.fx:update`。

请求体可选：

```json
{ "currencies": ["USD", "EUR"] }
```

- 不传时同步账户实际币种 + 常用币种。
- 主源 `open.er-api.com`，失败切 `frankfurter.app`。
- 返回每个币种的 `rate_to_cny`、`rate_date`、`source`、`status`。

## 4.3 M1 预算与规则

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET/POST | `/budgets` | `asset.budget:*` | 预算列表/创建 |
| GET/PUT/DELETE | `/budgets/:id` | `asset.budget:*` | 预算详情/更新/删除 |
| GET | `/budgets/progress` | `asset.budget:read` | 预算执行进度 |
| GET/POST | `/rules` | `asset.rule:*` | 分类规则列表/创建 |
| GET/PUT/DELETE | `/rules/:id` | `asset.rule:*` | 规则详情/更新/删除 |
| POST | `/rules/dry-run` | `asset.rule:read` | 试跑规则 |
| POST | `/journals/:id/apply-rules` | `asset.rule:update` | 对已有凭证应用 auto 规则 |

预算金额和规则 min/max 均为 string；`period_type=month|year`，`period_key=YYYY-MM|YYYY`。规则 `mode=dry_run|auto`，auto 规则会在创建凭证时自动补分类。

## 4.4 M2 提醒

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/reminders` | `asset.reminder:read` | 提醒列表，默认 open |
| POST | `/reminders/:id/read` | `asset.reminder:update` | 标记已读 |
| POST | `/reminders/scan` | `asset.reminder:update` | 手动扫描 |

提醒类型：`credit_card_bill`、`credit_card_repay`、`budget_overrun`、`insurance_premium`。每日 00:50 自动扫描，`dedup_key` 幂等。

## 4.5 M3 保险

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET/POST | `/insurance/policies` | `asset.insurance:*` | 保单列表/创建 |
| GET/PUT/DELETE | `/insurance/policies/:id` | `asset.insurance:*` | 保单详情/更新/删除 |
| GET/POST | `/insurance/policies/:id/insureds` | `asset.insurance:*` | 被保人 |
| DELETE | `/insurance/policies/:id/insureds/:insured_id` | `asset.insurance:update` | 移除被保人 |
| POST | `/insurance/policies/:id/premiums` | `asset.insurance:update` | 生成缴费计划 |
| GET | `/insurance/premiums` | `asset.insurance:read` | 缴费期次 |
| POST | `/insurance/premiums/:id/pay` | `asset.insurance:update` | 缴费并入账 |

缴费生成 `source=insurance`、`external_id=premium-<id>` 的复式凭证。支持 CNY/USD 保费：付款账户币种需与保费一致或为 CNY，跨币种按缴费日汇率折算 `amount_cny`。保单附件以 `attachments` JSON 保存 fileref，前端通过 RustFS 上传。

## 4.6 M4 年度报表与税务

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/reports/annual` | `asset.report:read` | 年度收支、月度、分类 |
| GET | `/reports/tax/export` | `asset.report:read` | CSV 税务导出 |
| POST | `/reports/archive` | `asset.report:update` | 归档年度报表摘要 |
| GET | `/reports/archives` | `asset.report:read` | 归档列表 |

参数：`year`、`subject_id`。CSV 带 UTF-8 BOM，字段为日期/类型/分类/商户/金额CNY/币种/来源/备注。

## 4.7 M5 投资主体

`zzz_ia_accounts` 增加 `subject_id`，`/zzz-asset/reconciliation?subject_id=` 同时过滤资产账户与 ia 账户。

通用券商/OpenClaw 只读接入：

```text
POST /zzz-ia/import/transactions/json
```

```json
{
  "account_id": "ia-account-uuid",
  "auto_create": true,
  "transactions": [
    {
      "trade_date": "2026-12-04",
      "trade_type": "buy",
      "code": "000001",
      "market": "CN-SZ",
      "name": "平安银行",
      "asset_type": "stock",
      "shares": 100,
      "price": 10,
      "fee": 5
    }
  ]
}
```

- 复用 CSV 导入的查重、自动建标的、持仓重放
- 重复导入按账户+标的+类型+日期+份额+价格元组跳过
- 只读接入：OpenClaw 或券商适配器只推送已成交数据，不自动交易

对账单文件导入支持 CSV、TSV、GBK 文本、XLSX；表头别名覆盖同花顺/渤海/中金常见字段，银证转账等非成交流水自动跳过。详见 [07-broker-import.md](07-broker-import.md)。

## 5. 错误码

| 码 | 含义 |
|---|---|
| 44009 | 财务主体不存在 |
| 44010 | 主体层级成环 |
| 44011 | 主体仍有子主体 |
| 44012 | 主体仍有账户 |
| 44013 | 父主体非法 |
| 44014 | 主体成员不存在 |
| 44015 | 账户共享不存在 |
| 44016 | 记账凭证不存在 |
| 44017 | 凭证借贷不平衡 |
| 44018 | 缺少汇率 |
| 44019 | 凭证已作废 |
| 44020 | 回收站条目不存在 |
| 44021 | 汇率同步失败 |
| 44022 | 资金链账户形成环 |
| 44023 | 预算不存在 |
| 44024 | 分类规则不存在 |
| 44025 | 保单不存在 |
| 44026 | 缴费期次不存在 |
| 44027 | 提醒不存在 |
