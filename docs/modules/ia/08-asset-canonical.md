# IA 资产主数据规范化：canonical ticker / MIC / 分类 / Provider symbol override（WFO-15）

> 迁移：`migrations/postgres/035_ia_asset_canonical.sql`
> 代码：`zzz/ia/asset_canonical.go`、`zzz/ia/model.go`、`zzz/ia/repository.go`、`zzz/ia/quote/*`
> 关联：WFO-14/16 统一市场数据 Provider 与 FX 解析；手动 FX 优先已于 WFO-14/16 落地。

---

## 1. 新增字段（`zzz_ia_assets`）

| 字段 | 说明 |
|---|---|
| `canonical_ticker` | 规范化标的标识，如 `600519.SH` / `000001.SZ` / `00700.HK` / `AAPL.US` |
| `mic` | ISO 10383 MIC 交易场所代码：`XSHG`（沪）、`XSHE`（深）、`XHKG`（港）；美股交易所不确定时留空由用户指定（如 `XNAS`/`XNYS`） |
| `asset_class` | 统一资产分类：`equity` / `etf` / `fund` / `cash`（存款）/ `fixed_income`（理财） |
| `region` | 资产地区：`CN` / `HK` / `US` |
| `provider_symbols` | JSONB 映射：provider → 覆盖 symbol，如 `{"eastmoney":"1.600519","tencent":"sh600519","fund":"270042"}` |

迁移 035 会为已有资产自动回填上述字段，并建立 canonical ticker / MIC / 分类索引。

---

## 2. 创建/更新 API

复用既有标的接口：

- `POST /api/v1/zzz-ia/assets`
- `PUT /api/v1/zzz-ia/assets/:id`
- 列表/详情响应自动包含新字段
- `GET /api/v1/zzz-ia/assets/resolve` 响应新增 `canonical_ticker`、`mic`、`asset_class`、`region`

创建请求示例：

```json
{
  "code": "600519",
  "name": "贵州茅台",
  "asset_type": "stock",
  "market": "CN-SH",
  "currency": "CNY",
  "provider_symbols": {
    "eastmoney": "1.600519",
    "tencent": "sh600519"
  }
}
```

自动派生规则（未显式提供时）：

- `canonical_ticker`：`CN-SH -> code.SH`、`CN-SZ -> code.SZ`、`HK -> code.HK`、`US -> upper(code).US`，其他保留原代码
- `mic`：`CN-SH -> XSHG`、`CN-SZ -> XSHE`、`HK -> XHKG`，其他为空
- `asset_class`：`stock -> equity`、`etf -> etf`、`fund -> fund`、`deposit -> cash`、`wealth -> fixed_income`
- `region`：`CN-SH/CN-SZ -> CN`、`HK -> HK`、`US -> US`
- `provider_symbols`：key 转小写并去空白、value 去空白、丢弃空值

更新时：

- 若未提供 `canonical_ticker/mic/asset_class/region`，且现有值为空或等于旧自动派生值，则按新的 code/market/asset_type 重算；
- 若现有值为用户自定义值，自动更新不会覆盖；显式提供则覆盖；
- `provider_symbols` 传 `{}` 可清空覆盖映射，不传保持原值。

---

## 3. 行情 Provider symbol override

`quote.AssetInfo` 新增 `ProviderSymbols`（以及 `CanonicalTicker/MIC`），行情刷新在构建 `AssetInfo` 时传入。

- `eastmoney`：`provider_symbols.eastmoney` 可直接指定东财 secid（逗号分隔允许多候选，如 `1.600519,116.00700`），跳过默认市场→secid 映射；非标准市场也可通过覆盖 symbol 启用；
- `tencent`：`provider_symbols.tencent` 直接作为腾讯行情代码（如 `sh600519`/`usAAPL`）；
- `fund`：`provider_symbols.fund` 覆盖天天基金代码，即使市场不是 `OTC` 也可在 `asset_type=fund` 时启用；
- K 线请求（定投模拟、建议 MA20/MA60）同样复用 `provider_symbols.eastmoney`：覆盖 secid 排在默认市场映射之前，支持逗号分隔多候选并去重，覆盖失败时仍可按默认映射回退；非标准市场只要提供覆盖即可拉取 K 线；
- Provider 的优先级/启用/断路器/健康统计仍由 WFO-14 的共享 `marketdata.Registry` 管理。

手动 FX 优先（WFO-15 关联项）：

- 手动写入 `PUT /api/v1/zzz-asset/fx-rates` 标记 `manual`；
- 自动同步 `auto:*` 不覆盖同日 `manual` 记录；手动写入可覆盖任何来源。

---

## 4. 测试状态（2026-12-16）

- 已通过：`go test -short ./zzz/ia ./zzz/ia/quote`、`go build ./...`。
  - canonical ticker/MIC/asset_class/region 推断、创建时自动补齐与自定义保留；
  - 更新时自动派生重算与用户自定义覆盖保留；
  - provider_symbols 规范化、JSON 往返与非法 JSON 容错；
  - Provider override：eastmoney 多候选 secid、tencent/fund 覆盖 symbol、非标准市场支持判断；
  - K 线 secid 候选：`TestKlineSecidCandidatesProviderOverride` 覆盖 eastmoney 覆盖优先/多候选/去重/默认映射回退、非标准市场与无覆盖场外基金场景。
- PG：2026-12-17 `./zzz/ia` 完整 PG 套件 567.0s 通过（含 035 迁移重放）。
- 生产验收（2026-12-17 通过）：生产数据库 applied=44；`GET /zzz-ia/assets` 返回 `canonical_ticker/mic/asset_class/region`（空 `provider_symbols` 按 omitempty 省略）；管理员标的规范化页面与 viewer 只读回归通过。
- 前端编辑页（本地实现）：`Go-Frontend-Core` 标的表单新增 canonical_ticker、MIC、asset_class、region、Provider Symbol 覆盖键值编辑，列表展示规范标识/MIC/分类/地区；解析标的时仅回填空的规范化字段，保存时留空字段不发送以保留后端自动派生或已有自定义值，`provider_symbols` 空对象可清除覆盖映射；本地 `npm run typecheck`、`npm run build`（11.72s，1593 modules）通过；真实页面联调与生产验收待网络恢复。
- K 线复用 provider 覆盖已在本地实现并通过短测（`TestKlineSecidCandidatesProviderOverride`）；真实行情联网验证待网络恢复后执行。
