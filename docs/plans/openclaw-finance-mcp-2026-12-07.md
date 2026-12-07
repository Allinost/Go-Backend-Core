# OpenClaw 财务 MCP 工具目录（2026-12-07）

> 端点：`POST /api/v1/integration/mcp`
> 认证：`X-API-Key` / Bearer API Key
> 作用域：查询 `owner:read`，写入 `owner:write`

## 投资分析 IA

| 工具 | 说明 |
|---|---|
| `ia.account.list` | 投资账户列表 |
| `ia.overview` | 组合总览 |
| `ia.position.list` | 持仓 |
| `ia.transaction.list` | 交易 |
| `ia.import.transactions_json` | JSON 交易导入 |
| `ia.import.transactions_csv` | CSV 对账单导入 |

## 资产管理

### 查询

| 工具 | 说明 |
|---|---|
| `asset.overview` | 资产总览 |
| `asset.account.list` | 账户列表 |
| `asset.ledger.list` | 旧版流水 |
| `asset.journal.list` | 复式凭证 |
| `asset.budget.list` | 预算 |
| `asset.budget.progress` | 预算执行 |
| `asset.rule.list` | 分类规则 |
| `asset.rule.dry_run` | 规则试跑 |
| `asset.reminder.list` | 财务提醒 |
| `asset.insurance.policy.list` | 保单 |
| `asset.report.annual` | 年度报表 |
| `asset.report.archives` | 报表归档 |

### 写入

| 工具 | 说明 |
|---|---|
| `asset.journal.create` | 创建复式凭证，默认 source=openclaw |
| `asset.journal.transfer` | 账户互转 |
| `asset.journal.refund` | 退款冲销 |
| `asset.journal.trash` | 凭证入回收站 |
| `asset.budget.create` | 创建预算 |
| `asset.rule.create` | 创建分类规则 |
| `asset.reminder.scan` | 扫描提醒 |
| `asset.insurance.policy.create` | 创建保单 |
| `asset.insurance.premium.generate` | 生成缴费计划 |
| `asset.insurance.premium.pay` | 缴费入账 |

## 典型调用

### 导入券商交易

```json
{
  "method": "tools/call",
  "params": {
    "name": "ia.import.transactions_json",
    "arguments": {
      "account_id": "ia-account-uuid",
      "auto_create": true,
      "transactions": [
        {
          "trade_date": "2026-12-04",
          "trade_type": "buy",
          "code": "000001",
          "market": "CN-SZ",
          "shares": 100,
          "price": 10,
          "fee": 5
        }
      ]
    }
  }
}
```

### 创建消费凭证

```json
{
  "method": "tools/call",
  "params": {
    "name": "asset.journal.create",
    "arguments": {
      "entry_type": "expense",
      "occurred_at": "2026-12-07",
      "vendor": "星巴克",
      "postings": [
        { "account_id": 1, "amount": "-35.00", "currency": "CNY" },
        { "account_id": 2, "amount": "35.00", "currency": "CNY" }
      ]
    }
  }
}
```

## 原则

- OpenClaw 负责券商连接、登录态、导出和归一化。
- 后端只接收已成交/已确认数据，不代持券商凭据。
- 所有写入走幂等键或业务查重，重复调用不会重复记账。
- 只有持仓没有成交时，不要伪造交易；后续单独做持仓快照导入。
