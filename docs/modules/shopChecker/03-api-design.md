# ShopChecker API 设计

## 1. 统一规范

### 响应格式

```json
// 成功
{ "code": 0, "message": "ok", "data": { ... } }
// 失败
{ "code": 30001, "message": "商品不存在", "detail": "..." }
```

- 路由前缀：`/api/v1/shopchecker`
- 鉴权：模块路由统一挂载登录中间件，所有接口均要求登录（`module.go:138-139`）
- 分页响应结构：`{ "items": [...], "has_more": bool, "total": int }`
- 平台取值：`jd`（京东桌面版）/ `jdm`（京东移动版）/ `qixian`（七鲜）/ `taobao`（淘宝）/ `tmall`（天猫）/ `pdd`（拼多多）/ `meituan`（美团团购）/ `meituan_hotel`（美团酒店）/ `meituan_groupbuy`（美团到店团购）

---

## 2. 商品管理（Products）

### 2.1 商品列表

```
GET /api/v1/shopchecker/products
```

Query 参数：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页条数，默认 20，最大 100 |
| platform | string | 否 | 按平台筛选（见第 1 节平台取值） |
| enabled | bool | 否 | 按启用状态筛选 |
| keyword | string | 否 | 按名称模糊搜索 |

响应：`{ items: [Product], has_more: bool, total: int }`

`Product` 主要字段：`_id`、`name`、`platform`、`url`、`image_url`、`target_price`、`price_drop_ratio`、`last_price`、`last_stock_status`、`last_checked_at`、`next_check_at`、`check_interval`、`cron_expr`、`custom_webhook_ids`、`enabled`、`remark`、`created_at`、`updated_at`。

### 2.2 创建商品

```
POST /api/v1/shopchecker/products
```

请求体：

```json
{
  "name": "某商品",
  "platform": "jd",
  "url": "https://item.jd.com/xxx.html",
  "image_url": "https://img.example.com/xxx.jpg",
  "target_price": 199.00,
  "price_drop_ratio": 0,
  "check_interval": "1h",
  "cron_expr": "",
  "custom_webhook_ids": ["wh-xxx", "wh-yyy"],
  "remark": "关注双11价格"
}
```

说明：

- `platform` 必填且必须为支持的平台；`url` 必填且为 http/https URL；`name` 必填。
- `target_price`、`price_drop_ratio`（0–100）均可选；`check_interval` 默认 `1h`，支持 Go duration 格式（如 `30m`/`1h`/`6h`）；`cron_expr` 优先级高于 `check_interval`，非法 cron 返回 `30103`。
- `custom_webhook_ids` 为空时，使用 Webhook 公共模块中标签为 `shopchecker` 的 Webhook。Webhook 配置的创建和管理见 `docs/modules/webhook/`。

### 2.3 获取商品详情

```
GET /api/v1/shopchecker/products/:id
```

返回 `Product`，不存在时返回 `30001`。

### 2.4 更新商品

```
PUT /api/v1/shopchecker/products/:id
```

允许部分更新，字段同创建接口，另支持 `enabled`。修改 `check_interval`/`cron_expr` 后立即重算 `next_check_at`。

### 2.5 删除商品

```
DELETE /api/v1/shopchecker/products/:id
```

### 2.6 手动执行检查

```
POST /api/v1/shopchecker/products/:id/check
```

立即对该商品执行一次价格检查（忽略 `next_check_at`），返回本次采集生成的最新价格记录 `PriceRecord`：

```json
{
  "id": 123,
  "product_id": "uuid",
  "price": 189.00,
  "original_price": 259.00,
  "title": "某商品标题",
  "stock_status": "in_stock",
  "is_notified": true,
  "error_msg": "",
  "created_at": "2026-12-22T10:00:00+08:00"
}
```

采集失败时返回对应错误（如 `30200` 价格抓取失败 / 平台登录失效）。

### 2.7 商品价格历史

```
GET /api/v1/shopchecker/products/:id/price-records
```

Query 参数：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| start | string | 否 | 开始时间 (RFC3339)，按 `created_at >= start` 过滤 |
| end | string | 否 | 结束时间 (RFC3339)，按 `created_at <= end` 过滤 |
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页条数，默认 20，最大 100 |

响应：`{ items: [PriceRecord], has_more: bool, total: int }`，按 `created_at` 倒序。`start`/`end` 非法或 `start > end` 返回 `30105`。

---

## 3. 通知与投递

ShopChecker 不自建 Webhook 配置管理，**所有 Webhook 的创建、编辑、测试、投递日志查询均在 `zzz/webhook` 模块中完成**，详见 `docs/modules/webhook/03-api-design.md`。

ShopChecker 仅提供降价通知的**业务记录查询**：

### 3.1 降价通知记录

```
GET /api/v1/shopchecker/products/:id/notification-logs
```

Query 参数：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页条数，默认 20，最大 100 |

响应：`{ items: [NotificationLog], has_more: bool, total: int }`，按 `created_at` 倒序。每条记录包含业务上下文：`id`、`product_id`、`price_record_id`、`webhook_ids`、`old_price`、`new_price`、`old_stock_status`、`new_stock_status`、`notify_type`（`price_drop` / `target_reached` / `stock_restore`）、`result_summary`（`all_success` / `partial` / `all_failed`）、`created_at`；投递详情需查 webhook 模块的投递日志。

---

## 4. 仪表盘

### 4.1 概览统计

```
GET /api/v1/shopchecker/dashboard
```

响应 `DashboardResp`：

```json
{
  "total_products": 10,
  "enabled_products": 8,
  "today_checks": 45,
  "today_notified": 2,
  "recent_drops": [
    {
      "product_id": "uuid",
      "name": "某商品",
      "platform": "jd",
      "old_price": 259.00,
      "new_price": 189.00,
      "drop_percent": 27.03,
      "dropped_at": "2026-12-22 10:00:00"
    }
  ]
}
```

- `today_checks`：当日价格记录数（含失败记录）；`today_notified`：当日已发送通知的价格记录数。
- `recent_drops`：最近 5 条通知记录（`omitempty`，无记录时不返回该字段）。

---

## 5. 业务错误码

| 错误码 | 常量 | 说明 |
|--------|------|------|
| 30001 | `ErrProductNotFound` | 商品不存在 |
| 30002 | `ErrPriceRecordNotFound` | 价格记录不存在 |
| 30003 | `ErrNotifLogNotFound` | 通知记录不存在 |
| 30100 | `ErrInvalidURL` | 无效的商品 URL |
| 30101 | `ErrInvalidPlatform` | 不支持的平台 |
| 30102 | `ErrInvalidInterval` | 无效的检查间隔 |
| 30103 | `ErrInvalidCronExpr` | 无效的 Cron 表达式 |
| 30104 | `ErrProductFieldsInvalid` | 商品字段不合法 |
| 30105 | `ErrInvalidTimeRange` | 无效的时间范围参数（start/end 非 RFC3339 或 start > end） |
| 30200 | `ErrFetchFailed` | 价格抓取失败 |
