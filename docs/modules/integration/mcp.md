# MCP 端点（/api/v1/integration/mcp）

> 用途：OpenClaw、LangBot 等 MCP 客户端直接调用集成动作，不需要为每个动作单独写 HTTP 封装。
> 实现：`internal/modules/integration/mcp.go`
> 协议：MCP Streamable HTTP + JSON-RPC 2.0
> 相关文档：[集成基座](index.md)｜[网络与部署](connectivity.md)｜[接入示例](examples.md)

## 1. 端点与认证

| 项目 | 值 |
|---|---|
| URL（1panel-network） | `http://gobackendcore:29090/api/v1/integration/mcp` |
| URL（EasyTier 开发） | `https://et.example.com:29090/api/v1/integration/mcp` |
| Method | `POST`（JSON-RPC）；`DELETE` 结束会话；`GET` 不提供 SSE |
| 认证 | `X-API-Key: gbk_xxx` 或 `Authorization: Bearer gbk_xxx` |
| 协议版本 | `2025-06-18` / `2025-03-26`（Streamable HTTP） |
| 会话 | 无状态，不返回 `Mcp-Session-Id` |
| 幂等 | 写操作可在 `arguments.request_id` 传幂等键 |
| 限流 | 按 API Key 每分钟配额（`integration.rate_limit`） |

MCP 客户端推荐用 Header 传 Key；不支持自定义 Header 的客户端可用 Bearer 形式。控制台 JWT 也能通过认证，但不建议给外部工具使用。

### 1.1 生成 MCP / OpenClaw API Key

`POST /api/v1/auth/api-keys` 支持显式传递 `expires_in`：

- `"never"`：永久有效，响应中 `expires_at` 为 `null`。
- 正时长（如 `"720h"`、`"2160h"`）：按当前时间计算过期时间。
- 空字符串、非正时长或无法解析的值：返回 400，不会静默创建永久 Key。
- 未传 `expires_in` 字段时为兼容历史行为保持永久有效。

```bash
# 通用 MCP Key：只读，永久有效
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"mcp-readonly","scopes":"owner:read","expires_in":"never"}'

# 通用 MCP Key：读写，永久有效
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"mcp-readwrite","scopes":"owner:read,owner:write","expires_in":"never"}'
```

OpenClaw 专用 Key（永久有效，默认读写，可按需设置权限）：

```bash
# 默认读写（owner:read,owner:write）
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys/openclaw" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"OpenClaw 集成"}'

# 只读
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys/openclaw" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"OpenClaw 只读","access":"read"}'

# 自定义权限（仅允许业务读写/客服/owner:* / customer:*；*:* 与 integration:manage 仅管理员可用）
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys/openclaw" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"OpenClaw 自定义","scopes":"owner:read,customer:read"}'

# 全局 OpenClaw Key（永久有效，作用域 *:*，仅管理员可创建）
curl -s -X POST "$BACKEND_URL/api/v1/auth/api-keys/openclaw" \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"OpenClaw 全局","access":"global"}'
```

说明：普通用户试图在 `/auth/api-keys/openclaw` 中传 `*:*` / `integration:manage` 或 `access=global` 会返回 400/403；管理员可用 `{"access":"global"}` 或 `{"scopes":"*:*"}` 创建跨模块全局 Key。通用 `/auth/api-keys` 同样限制非管理员申请全局作用域（空作用域非管理员默认 `owner:read,owner:write`，管理员默认 `*:*`），更新接口校验作用域与 `status`（仅 `active`/`disabled`）。集成动作执行时透传调用者用户 ID 与管理员标记，非管理员 JWT 仅拥有常规个人作用域，Wellness/Goals/Rebalance/FinanceHealth 动作按真实用户隔离。

前端入口：

- 「Goodser → 设置 → API 密钥」提供 Goodser 作用域的「创建 OpenClaw Key」入口，默认读写且永久有效，可切换只读预设或逐项调整权限。
- 右上角「设置 → 后端设置」提供管理员专用的「创建全局 OpenClaw Key」入口，创建跨模块 `*:*` 永久 Key。

## 2. 客户端配置

### 2.1 OpenClaw

```json5
{
  mcp: {
    servers: {
      goodser: {
        url: "http://gobackendcore:29090/api/v1/integration/mcp",
        transport: "streamable-http",
        enabled: true,
        headers: { "X-API-Key": "${GOODSER_API_KEY}" },
        toolFilter: {
          include: ["goodser_*"]
        }
      }
    }
  }
}
```

开发环境把 `url` 换成 `https://et.example.com:29090/api/v1/integration/mcp`。

### 2.2 LangBot

在 LangBot 的 MCP 服务配置中新增一个 Streamable HTTP 服务：

- URL：`http://gobackendcore:29090/api/v1/integration/mcp`
- Header：`X-API-Key: <langbot-customer-key>`
- 只保留 customer 工具（或通过 LangBot 侧工具白名单限制）

不同 LangBot 版本的字段名以管理界面为准；协议层与 OpenClaw 相同。

## 3. 协议交互

### 3.1 initialize

请求：

```bash
curl -s -X POST http://gobackendcore:29090/api/v1/integration/mcp \
  -H "X-API-Key: $GOODSER_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "jsonrpc":"2.0",
    "id":1,
    "method":"initialize",
    "params":{
      "protocolVersion":"2025-06-18",
      "capabilities":{},
      "clientInfo":{"name":"openclaw","version":"1.0"}
    }
  }'
```

响应：

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2025-06-18",
    "capabilities": { "tools": { "listChanged": false } },
    "serverInfo": {
      "name": "go-backend-core-integration",
      "version": "1.0.0"
    },
    "instructions": "..."
  }
}
```

### 3.2 tools/list

```bash
curl -s -X POST http://gobackendcore:29090/api/v1/integration/mcp \
  -H "X-API-Key: $GOODSER_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
```

工具名规则：动作名中的 `.` 替换为 `_`。

| 动作 | MCP 工具名 |
|---|---|
| `goodser.stock.query` | `goodser_stock_query` |
| `goodser.order.create` | `goodser_order_create` |
| `goodser.customer.stock_query` | `goodser_customer_stock_query` |
| `goodser.customer.order_request` | `goodser_customer_order_request` |

`tools/list` 会按当前 API Key 的作用域过滤，只返回可调用的工具。

### 3.3 tools/call

```bash
curl -s -X POST http://gobackendcore:29090/api/v1/integration/mcp \
  -H "X-API-Key: $GOODSER_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "jsonrpc":"2.0",
    "id":3,
    "method":"tools/call",
    "params":{
      "name":"goodser_stock_query",
      "arguments":{
        "params":{
          "inventory_id":"<inventory-id>",
          "keyword":"徽章",
          "page":1,
          "page_size":20
        }
      }
    }
  }'
```

响应：

```json
{
  "jsonrpc": "2.0",
  "id": 3,
  "result": {
    "content": [
      { "type": "text", "text": "{\"items\":[...]}" }
    ],
    "structuredContent": { "items": [] },
    "isError": false
  }
}
```

说明：

- `arguments.params` 与动作网关的 `params` 完全一致。
- 也兼容直接传 `arguments`（不包 `params`），但推荐统一包一层，避免与动作字段重名。
- 动作执行失败时返回 `isError: true`，`content[0].text` 是错误信息；协议错误才返回 JSON-RPC `error`。
- 服务端会把 MCP 调用写入 `zzz_integration_action_logs`，`auth_method` 为 `apikey`。

### 3.4 写操作幂等

写操作（`mutating=true`）可以在 `arguments` 里带 `request_id`：

```json
{
  "jsonrpc": "2.0",
  "id": 4,
  "method": "tools/call",
  "params": {
    "name": "goodser_order_create",
    "arguments": {
      "request_id": "n8n-order-20261103-001",
      "params": {
        "inventory_id": "<inventory-id>",
        "order_info": "n8n 自动补货",
        "items": [{ "product_id": "<product-id>", "quantity": 1 }]
      }
    }
  }
}
```

规则：

- 相同 `调用方 + 动作 + request_id` 只执行一次，重复提交返回首次结果。
- 幂等缓存默认保留 24 小时（`integration.idempotency.ttl_seconds`）。
- 只缓存成功结果；失败后可安全重试。
- 命中缓存时，MCP 结果会带 `_meta.replayed=true`。
- 不传 `request_id` 时保持原行为，不做幂等。
- `request_id` 由调用方生成，建议用业务单号或 UUID，不要每次重试都换新值。

### 3.5 通知与关闭

- `notifications/initialized`：返回 `202 Accepted`，无响应体。
- `DELETE /api/v1/integration/mcp`：返回 `204 No Content`，当前无状态，仅用于协议兼容。
- `GET /api/v1/integration/mcp`：返回 `405`，不支持服务端主动推送。
- 如果客户端只接受 `Accept: text/event-stream`，POST 响应会用 SSE 返回单次 JSON-RPC 结果；同时接受 JSON 时优先返回 JSON。

## 3.6 资产 / 美食工具（OpenClaw）

资产模块注册的 MCP 工具：

| 工具名 | 作用域 | 说明 |
|---|---|---|
| `asset_overview` | `owner:read` | 总资产/总负债/净资产/流动性/币种 |
| `asset_category_list` | `owner:read` | 资产分类 |
| `asset_account_list` | `owner:read` | 账户 |
| `asset_item_list` | `owner:read` | 储值/续费/固定资产条目 |
| `asset_ledger_list` | `owner:read` | 收支/转账流水 |
| `asset_ledger_create` | `owner:write` | 写入分类账单，默认 `source=openclaw`，同步回写账户余额 |
| `asset_ledger_batch_create` | `owner:write` | 批量写入分类账单（`source+external_id` 幂等，单次最多 10000 条） |
| `asset_ledger_update` | `owner:write` | 修改账单流水并回写余额差额 |
| `asset_ledger_delete` | `owner:write` | 删除账单流水并回滚余额 |
| `asset_category_update` / `asset_category_delete` | `owner:write` | 修改/删除资产分类 |
| `asset_account_update` / `asset_account_delete` | `owner:write` | 修改/删除资产账户 |
| `asset_account_create` | `owner:write` | 创建资产账户 |
| `asset_item_create` | `owner:write` | 创建储值/续费/固定资产条目 |
| `asset_fx_upsert` | `owner:write` | 写入汇率 |
| `asset_snapshot_create` | `owner:write` | 生成资产快照 |
| `asset_bill_monthly` | `owner:read` | 月度账单 |
| `asset_bill_yearly` | `owner:read` | 年度账单 |
| `asset_fx_list` | `owner:read` | 最新汇率 |
| `asset_retirement_plan_get` | `owner:read` | 获取退休方案详情（含阶段/福利/事件/资产关联/情景） |
| `asset_retirement_plan_create` | `owner:write` | 创建退休方案；支持 `request_id` 幂等与审计，输入包含阶段/福利/事件/资产关联等 |
| `asset_retirement_baseline_derive` | `owner:read` | 只读派生财富/账本支出/保险/IA/Goals 基线与建议（不自动写入） |
| `asset_retirement_simulate` | `owner:read` | 新契约退休模拟：`plan_id` 必填，默认 MC 10000 paths + 多情景 + 敏感性 + 风险门禁；拒绝旧参数与 `save_run=true`（保存快照走 HTTP API 并需 `asset.retirement.update`） |
| `asset_retirement_compare` | `owner:read` | 退休方案多情景对比（保守/基准/乐观/压力，可按 `scenario_codes` 过滤） |

美食模块注册的只读工具：

| 工具名 | 作用域 | 说明 |
|---|---|---|
| `food_merchant_list` | `owner:read` | 店铺/分店 |
| `food_offer_list` | `owner:read` | 团购/外卖优惠 |
| `food_offer_today` | `owner:read` | 今日推荐 |
| `food_calendar_low_price` | `owner:read` | 低价日历 |
| `food_stored_value_list` | `owner:read` | 储值卡 |
| `food_stored_value_txn` | `owner:write` | 储值卡充值/消费/退款/退卡/调整 |
| `food_recipe_list` | `owner:read` | 菜谱/菜单 |
| `food_merchant_tag_list` | `owner:read` | 店铺优缺点/标签列表，参数 `{merchant_id, tag_type?}` |
| `food_merchant_tag_create` | `owner:write` | 新建店铺标签，参数 `{merchant_id, tag_type, tag, sort_order?}` |
| `food_merchant_tag_update` | `owner:write` | 修改店铺标签，参数 `{id, tag_type?, tag?, sort_order?}` |
| `food_merchant_tag_delete` | `owner:write` | 删除店铺标签，参数 `{id}` |

基础日历模块（`internal/modules/calendar`，2026-12-21 新同步）注册的只读 MCP 工具：

| 工具名 | 作用域 | 说明 |
|---|---|---|
| `calendar_day` | `owner:read` | 单日日历（工作日/周末/法定节假日/调休），参数 `{date}` |
| `calendar_month` | `owner:read` | 整月日历，参数 `{year, month}` |
| `calendar_range` | `owner:read` | 日期范围日历（最多 366 天），参数 `{from, to}` |
| `calendar_holidays` | `owner:read` | 年度法定节假日区间，参数 `{year}` |
| `calendar_meta` | `owner:read` | 数据源、支持年份与今日日历 |

投资分析 IA 模块（`zzz/ia`，2026-12-21 同步导入复核动作）的 MCP 工具：

| 工具名 | 作用域 | 说明 |
|---|---|---|
| `ia_import_review_batches` | `owner:read` | 导入待复核批次列表 |
| `ia_import_review_rows` | `owner:read` | 待复核行列表 |
| `ia_import_review_row_get` | `owner:read` | 单行详情，参数 `{id}` |
| `ia_import_review_confirm` | `owner:write` | 确认导入单行，参数 `{id, note?}` |
| `ia_import_review_ignore` | `owner:write` | 忽略单行，参数 `{id, note?}` |
| `ia_import_review_reimport` | `owner:write` | 修正后重导，参数 `{id, ...ImportTransactionItem}` |
| `ia_import_review_batch` | `owner:write` | 批量确认/忽略，参数 `{ids, action, note?}`，单次最多 200 行 |
| `ia_import_review_export` | `owner:read` | 按筛选导出复核行 CSV（最多 5000 行），参数 `{batch_id?, status?, account_id?}`，返回 `{content_type, csv}` |

个人健康管理模块（`zzz/wellness`，2026-12-21 新同步）注册的 MCP 工具：

| 工具名 | 作用域 | 说明 |
|---|---|---|
| `wellness_profiles_list` | `owner:read` | 健康档案列表（分页/主体/关键词过滤） |
| `wellness_profile_get` | `owner:read` | 健康档案详情，参数 `{id}` |
| `wellness_profile_create` | `owner:write` | 创建健康档案（最小化规划信息，不保存病历/影像原文） |
| `wellness_profile_update` | `owner:write` | 更新健康档案，参数 `{id, ...UpdateProfileReq}` |
| `wellness_profile_delete` | `owner:write` | 软删除健康档案并级联软删除预算/情景，参数 `{id}` |
| `wellness_budgets_list` | `owner:read` | 医疗/长期照护预算列表（可按 profile_id/subject_id 过滤） |
| `wellness_budget_create` | `owner:write` | 创建预算假设（金额固定 4 位小数，含起始年龄/通胀率/数据质量/来源） |
| `wellness_budget_update` | `owner:write` | 更新预算，参数 `{id, ...UpdateBudgetReq}` |
| `wellness_budget_delete` | `owner:write` | 删除健康预算，参数 `{id}` |
| `wellness_scenarios_list` | `owner:read` | 健康寿命情景列表（默认优先） |
| `wellness_scenario_create` | `owner:write` | 创建健康寿命情景（健康寿命年限/照护持续年数/启用/默认） |
| `wellness_scenario_update` | `owner:write` | 更新健康寿命情景，参数 `{id, ...UpdateScenarioReq}` |
| `wellness_scenario_delete` | `owner:write` | 删除健康寿命情景，参数 `{id}` |
| `wellness_retirement_suggestions` | `owner:read` | 只读生成医疗/长期照护退休现金流事件建议，参数 `{id, start_month?}`；不自动写入退休方案 |

财务健康模块 `finance.health.findings` 支持 `category=wellness`，返回 `wellness.profile_incomplete` / `wellness.budget_unconfirmed` / `wellness.insurance_coverage_gap` 等只读建议。

示例：OpenClaw 写一笔分类支出

```json
{
  "jsonrpc": "2.0",
  "id": 10,
  "method": "tools/call",
  "params": {
    "name": "asset_ledger_create",
    "arguments": {
      "request_id": "openclaw-20261129-001",
      "params": {
        "entry_type": "expense",
        "category_id": 3,
        "amount": 12.5,
        "currency": "CNY",
        "occurred_at": "2026-11-29 13:30:00",
        "note": "OpenClaw 自动记账"
      }
    }
  }
}
```

`asset.ledger.create` 是 mutating 动作，`request_id` 相同会命中幂等缓存并返回 `_meta.replayed=true`。

---

## 4. 作用域与工具可见性

| API Key 作用域 | 可见工具 |
|---|---|
| `owner:read` | 库存、订单查询、统计、组合包、捆、字典 |
| `owner:write` | 订单创建/确认/取消、退货、组合包/捆写入 |
| `customer:read` | `goodser_customer_stock_query` |
| `customer:order_request` | `goodser_customer_order_request` |
| `*` / `*:*` | 全部（仅限控制台/管理员，不建议外部工具使用） |

LangBot 必须使用 customer Key；即使它拿到 owner 工具名，服务端也会返回 `isError: true`。

## 5. 错误码

| 场景 | 响应 |
|---|---|
| JSON 不合法 / 请求体为空 | HTTP 400，JSON-RPC `-32700` |
| 不是对象/数组、缺少 method | HTTP 400，JSON-RPC `-32600` |
| 未知 method | JSON-RPC `-32601` |
| 未知工具、缺少工具名、参数格式错误 | JSON-RPC `-32602` |
| 缺少作用域 / 动作执行失败 | HTTP 200，`result.isError = true` |
| 未认证 / Key 无效 | HTTP 401 |
| 超过 API Key 每分钟配额 | HTTP 429 |
| Content-Type 不是 application/json | HTTP 415 |
| 请求体超过 1MB | HTTP 413 |

## 6. 接口测试

在 n8n / OpenClaw / LangBot 所在容器内：

```bash
# 1. 初始化
docker exec n8n sh -lc "wget -qO- \
  --header='X-API-Key: gbk_xxx' \
  --header='Content-Type: application/json' \
  --post-data='{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\"}}' \
  http://gobackendcore:29090/api/v1/integration/mcp"

# 2. 工具列表
docker exec n8n sh -lc "wget -qO- \
  --header='X-API-Key: gbk_xxx' \
  --header='Content-Type: application/json' \
  --post-data='{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}' \
  http://gobackendcore:29090/api/v1/integration/mcp"
```

开发机可直接用 `curl`，地址换成 `https://et.example.com:29090/api/v1/integration/mcp`。

## 7. 当前限制

- Goodser 的主要动作已提供字段级 `params` JSON Schema；未配置 schema 的动作仍回退为通用 `params` 对象。
- 无状态实现，不支持服务端主动通知；工具调用是请求-响应模式。客户端只接受 SSE 时可用 SSE 返回单次响应，但 GET 不保持长连接。
- 仅支持 Streamable HTTP 传输（`2025-03-26` 及以上），不支持旧版 `2024-11-05` 的 HTTP+SSE 双端点传输。
- 幂等缓存单实例内用 singleflight 合并并发；多实例部署时依赖 Redis 存储，极端并发下仍建议调用方使用稳定 `request_id` 并做结果校验。
- 不支持 OAuth 授权流程，使用现有 API Key。
- 工具名做了点号转下划线处理；如果客户端允许点号，也接受原始动作名。
- MCP 端点与动作网关共享同一套作用域和日志，不额外引入权限模型。

## 8. 安全建议

1. 只允许 1panel-network / EasyTier 访问，不要公网暴露。
2. OpenClaw / LangBot 各用独立 Key；OpenClaw 使用专用 Key（默认读写，只查数据时切换只读），LangBot 只给 customer 作用域。
3. 写操作工具在 Agent 侧要求二次确认，尤其是 `goodser_order_create`、`goodser_order_cancel`、`goodser_return_confirm`。
4. 默认不要用 `*:*` Key；如确需跨模块全局 OpenClaw Key，仅管理员可通过 `access=global` 创建，并只配置给受信任的 OpenClaw 实例。
5. 写操作重试必须复用同一个 `request_id`；不要每次重试生成新值。
6. 关注 `HTTP 429`，按 API Key 的每分钟配额调整 `integration.rate_limit.requests_per_minute`。
7. 定期轮换 Key，并检查 `zzz_integration_action_logs` 的异常调用与 `replayed` 记录。
