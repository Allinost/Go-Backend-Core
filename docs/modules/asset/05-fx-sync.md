# asset 汇率同步（M0-03）

> 目标：每天自动更新 `zzz_asset_fx_rate`，为资产总览、期初迁移、复式记账提供 CNY 折算汇率。
> 语义：`1 单位 currency = rate_to_cny CNY`。

## 1. 免费数据源

| 源 | 地址 | 费用/Key | 更新频率 | CNY | 备注 |
|---|---|---|---|---|---|
| ExchangeRate-API Open | `https://open.er-api.com/v6/latest/USD` | 免费、无需 Key | 每天约 00:00 UTC | 支持 | **主源**，一次返回全币种 |
| 新浪外汇 | `https://hq.sinajs.cn/list=fx_susdcny,...` | 免费、无需 Key | 实时/交易日 | 支持 | **国内备用**，需 Referer |
| Frankfurter | `https://api.frankfurter.app/latest?from=USD&to=CNY` | 免费、无需 Key | 工作日 ECB 收盘后 | 支持 | **第三备用**，ECB 参考汇率 |

选择理由：`open.er-api.com` 每天全量更新，适合作为主源；新浪外汇在国内网络更易访问，作为第二备用；Frankfurter 作为最后兜底。三者都不需要注册和 API Key。

## 2. 同步逻辑

```text
按 Provider 优先级遍历已启用来源（每个 Provider 独立断路器）
  open-er-api（主源）→ sina（国内备用，GBK）→ frankfurter（最后兜底）
  └─ 前序来源缺失的币种由后续来源补齐；全部失败：任务报错，保留数据库旧汇率
```

Provider 优先级、启用状态、健康快照与手动汇率优先规则详见 [08-marketdata-providers.md](08-marketdata-providers.md)。

- 基准币种 USD，CNY 汇率 = `rates.CNY`。
- 其他币种：`rate_to_cny = rates.CNY / rates[currency]`。
- 结果保留 8 位小数，写入 `NUMERIC(20,8)`。
- `rate_date` 使用数据源日期，避免同一天重复插入。
- 幂等：`ON CONFLICT (currency, rate_date) DO UPDATE`。
- 缺汇率的币种跳过，不影响其他币种；主源整体失败才切换备用源。

## 3. 同步范围

默认同步：

```text
USD EUR HKD JPY GBP AUD CAD SGD
```

同时自动合并：

- `zzz_asset_account` 中实际使用的非 CNY 币种
- 手动调用时传入的 `currencies`

## 4. 调度

| 任务 | Cron | 说明 |
|---|---|---|
| `asset_fx_sync` | `0 20 8 * * *` | 每天 08:20（北京时间）同步汇率 |
| `asset_daily_snapshot` | `0 5 0 * * *` | 每天 00:05 资产快照 |
| `asset_journal_purge` | `0 40 0 * * *` | 每天 00:40 清理 30 天前凭证回收站 |

汇率任务在 UTC 00:20（北京时间 08:20）执行，给数据源留出更新时间；失败不会清空旧汇率。
同步结果会镜像到 IA 汇率表 `zzz_ia_fx_rates`（base_ccy=CNY），投资分析「汇率与趋势」页面与资产汇率保持同一份数据。

## 5. 手动接口与新鲜度

```text
GET  /api/v1/zzz-asset/fx-rates/status
POST /api/v1/zzz-asset/fx-rates/sync
权限：读取 asset.fx:read，同步 asset.fx:update
```

- `/status` 返回每个币种最新汇率、日期、年龄小时数、是否超过 36 小时未更新。
- 后端启动时会异步执行一次 `EnsureFxRatesFresh`：常用币种缺失或超过 36 小时未更新时自动补同步。
- 因此即使集中调度器没有运行，只要后端重启也会自动更新汇率。
- MCP 工具：`asset.fx.status`、`asset.fx.sync`。

请求体可省略：

```json
{ "currencies": ["USD", "EUR"] }
```

响应：

```json
[
  {
    "currency": "USD",
    "rate_to_cny": 6.674984,
    "rate_date": "2026-12-03",
    "source": "open.er-api.com",
    "status": "updated"
  }
]
```

## 6. 运维建议

- 生产首次上线前先手动触发一次，确认 USD 汇率写入成功。
- 022 期初迁移会读取 `rate_date <= 2027-01-01` 的最新汇率；如果 2027-01-01 尚未到来，当前最新汇率也可用，但建议上线前补一条 2027-01-01 的汇率。
- 数据源不可用时，旧汇率继续生效；资产总览的 `missing_fx` 会提示缺汇率币种。
- 如果未来需要中国人民银行/中国银行牌价，可新增 provider，但不要用爬虫作为唯一来源。
