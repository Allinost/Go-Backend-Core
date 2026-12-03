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
