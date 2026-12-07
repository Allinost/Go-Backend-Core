# OpenClaw 券商 MCP 接入架构（2026-12-04）

## 结论

推荐让 **OpenClaw 负责券商连接与数据获取**，后端只做标准化的只读接收与投资台账。

```text
渤海 / 中金 / 同花顺 / 通达信
        ↓ OpenClaw 券商 MCP / skill / 导出自动化
OpenClaw 归一化为交易列表
        ↓ MCP tools/call 或 REST
后端 ia.import.transactions_json
        ↓
zzz_ia_transactions + 持仓重放 + 资产对账
```

这样做的原因：

- 渤海、中金零售端没有稳定公开 API，券商适配和登录态更适合放在 OpenClaw。
- 后端不保存券商密码、Cookies、短信验证码，降低安全边界。
- 后端继续作为投资交易/持仓真值，负责查重、成本法、持仓重放、报表和对账。
- OpenClaw 的券商 MCP 可以替换/升级，不影响后端数据模型。

## 后端 MCP 端点

```text
POST /api/v1/integration/mcp
```

认证：`X-API-Key` 或 Bearer API Key。  
作用域：查询用 `owner:read`，导入用 `owner:write`。

已注册的 IA 工具：

| 工具 | 作用域 | 说明 |
|---|---|---|
| `ia.account.list` | owner:read | 投资账户列表，可按主体过滤 |
| `ia.overview` | owner:read | 组合总览 |
| `ia.position.list` | owner:read | 持仓列表 |
| `ia.transaction.list` | owner:read | 交易列表 |
| `ia.import.transactions_json` | owner:write | 标准化 JSON 交易导入 |
| `ia.import.transactions_csv` | owner:write | CSV 对账单导入 |

资产模块原有 `asset.*` 工具继续可用。

完整财务 MCP 工具目录见 [openclaw-finance-mcp-2026-12-07.md](openclaw-finance-mcp-2026-12-07.md)。

## 推荐 OpenClaw 流程

1. OpenClaw 用券商 MCP/skill 登录渤海/中金/同花顺，拉取成交或交割单。
2. 过滤掉委托、撤单、银证转账、资金划转、新股/红股入账。
3. 归一化为标准字段：
   `trade_date, trade_type, code, market, name, asset_type, shares, price, fee, tax, amount, settle_date`
4. 调用 `ia.import.transactions_json`。
5. 用 `ia.transaction.list` / `ia.position.list` / `ia.overview` 校验结果。
6. 如导入失败，按返回行号和错误修正后重试；重复数据会自动跳过。

## 关键约束

- 只读：只推送已成交数据，不调用交易/撤单接口。
- 幂等：后端按 `账户+标的+类型+日期+份额+价格` 查重。
- 币种：目前 IA 交易导入默认按账户/标的币种，跨币种估值沿用 IA 现有汇率逻辑。
- 如果 OpenClaw 只能拿到“当前持仓”而没有成交明细：
  - 不能可靠重建成本和已实现收益；
  - 需要新增“持仓快照导入”作为估值补充，不能伪装成交易。
- 券商凭据只放 OpenClaw，不放 GBC 数据库。

## 后续可选

1. OpenClaw 侧 skill：渤海/中金/同花顺导出 → 标准 JSON。
2. 后端新增 `ia.position.snapshot.import`，用于只有持仓没有成交流水的场景。
3. 资金流水导入（银证转账）单独建模，不混入交易表。
4. 在 OpenClaw 侧做定时任务，后端只接收幂等导入。
