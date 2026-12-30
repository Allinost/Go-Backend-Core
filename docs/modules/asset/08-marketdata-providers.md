# 统一市场数据 Provider 与多币种 FX 解析（marketdata）

> 共享包：`internal/services/marketdata`
> 接入：资产 FX 同步/Provider 健康与配置、资产账务/保险汇率解析、IA 行情 Provider 健康
> 关联：WFO-14（统一 quote/FX Provider 注册、优先级、启用、fallback、独立断路器、健康状态）与 WFO-16（历史日期、反向/传递推导、最近可用日期、GBp/GBX 归一化、来源与过期标记）

---

## 1. 共享 Provider 注册表

`marketdata.Registry` 为每个 `kind + name` Provider 维护：

- `priority`：数值越小越优先；同优先级按注册顺序稳定排序；
- `enabled`：禁用后不参与 `Ordered` 调度，直接 `Execute` 返回 `ErrProviderDisabled`；
- 独立断路器：每个 Provider 独立 `FailureThreshold` + `Cooldown`；连续失败达到阈值进入 `open`，冷却期内调用返回 `ErrCircuitOpen`，冷却结束后进入 `half_open` 探测，成功恢复 `closed` 并清零连续失败计数；
- 健康统计：`circuit_state`、连续失败、累计成功/失败、最近错误/时间、最近成功时间、`open_until`、冷却秒数。

### 1.1 FX（资产模块）

默认 Provider（`kind=fx`）：

| Provider | 优先级 | 说明 |
|---|---|---|
| `open-er-api` | 10 | open.er-api.com，主源 |
| `sina` | 20 | 新浪外汇，国内可访问备用 |
| `frankfurter` | 30 | frankfurter.app，最终备用 |

同步流程：

1. 按优先级遍历已启用 Provider，每个 Provider 调用经过独立断路器；
2. 成功返回的币种写入结果；若目标币种未覆盖，继续由下一个 Provider 补齐；
3. 所有 Provider 均失败时返回 `ErrFxSyncFailed` 并保留旧汇率；
4. 手动汇率优先级：手动写入的 `note` 以 `manual` 标记；自动同步（`auto:*`）遇到同日已有 `manual` 记录时不会覆盖；手动写入可覆盖任意来源；
5. 配置持久化：`PUT /fx-rates/providers/:name` 的启用状态与优先级写入配置中心 `system_config`（键 `marketdata.fx.providers`），asset 模块启动时加载并应用；配置中心不可用时降级为进程内配置，保存失败会回滚内存变更并返回错误。

新增 API（资产模块前缀 `/api/v1/zzz-asset`）：

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/fx-rates/providers` | `asset.fx.read` | 返回 FX Provider 健康/优先级/启用/熔断状态 |
| PUT | `/fx-rates/providers/:name` | `asset.fx.update` | body `{ "enabled": true, "priority": 10 }`，调整启用状态或优先级 |
| GET | `/fx-rates/resolve?base=&quote=&date=&max_stale_days=` | `asset.fx.read` | 历史/最新汇率解析结果（含推导路径/来源/过期标记） |

### 1.2 行情（IA quote 包）

`zzz/ia/quote.Registry` 接入同一 `marketdata.Registry`：

- 默认注册 `eastmoney`（priority 10）、`tencent`（20）、`fund`（30）；
- `Fetch` 按启用状态/优先级遍历并在每个 Provider 独立断路器保护下调用，失败自动 fallback；
- 支持 `RegisterProvider(p, priority, enabled)`、`SetProviderEnabled`、`SetProviderPriority`、`ProviderHealth`；
- 新增只读接口：`GET /api/v1/zzz-ia/quotes/providers` 返回行情 Provider 健康快照；
- 个股行情（持仓/自选/关注代码刷新、K 线）东财失败自动回退腾讯（沪深/ETF/港/美实时，腾讯独立客户端与断路器，不受东财熔断影响）。

### 1.3 全市场筛选快照降级（IA）

- 腾讯提供按代码批量实时行情/K 线，但无可直接替代的全市场筛选列表接口；不新增密钥或抓取未授权数据。全市场筛选保留可插拔 `quote.ScreenProvider` 接口（当前 `eastmoney`），由 `zzz/ia/screen_snapshot_cache.go` 提供独立降级路径：
  - 内存 last-good + 本地文件 `data/ia_screen_snapshot.json`（`data` 卷持久化，无需 PG 迁移），成功刷新原子写入；
  - Eastmoney 失败时在 `stale_ttl` 内返回 last-good 并标记 `stale/degraded/fallback_reason`；从未成功或过期返回 `degraded_empty`，启动预热不阻塞、不刷 Error；
  - 失败冷却（默认 1m）+ 串行刷新防并发风暴；移除同一 Eastmoney 主机的单股 fallback 放大请求；
  - 配置 `marketdata.ia_screen`（`eastmoney_enabled/providers/cache_file/ttl/stale_ttl/failure_cooldown/warm_pages`，均有默认值，生产无需新 env）；
  - 结构化日志字段 `provider/source/stale/age/fallback_reason`；状态接口 `GET /api/v1/zzz-ia/screen/snapshot/status`（含计数），筛选响应内嵌 `snapshot` 元数据。

---

## 2. 多币种 FX 解析（FXResolver）

`marketdata.FXResolver` 基于 `RateLoader` 返回的汇率记录构建有向图，支持：

- **历史日期查询**：`date` 为空取今天，否则按 `YYYY-MM-DD` 查询；loader 负责返回查询日前最近可用记录（最近可用日期策略）；
- **直接推导**：`base -> quote` 存在直接记录；
- **反向推导**：`quote -> base` 存在记录时取倒数；
- **传递推导**：经最多 3 跳（如 `USD -> CNY -> EUR`）合成，沿路径连乘；
- **小币种归一化**：`GBp`/`GBX`/`GBP_PENCE`/`GBP_MINOR` 归一化为 `GBP`（`1 GBX = 0.01 GBP`），在记录边、查询币种、结果汇率三处正确处理因子；
- **来源与过期标记**：结果包含 `source`、`rate_date`、`age_days`、`max_stale_days`、`stale`、`derivation`、`path`、`warnings`；合成多日记录时取最早日期并给出警告。

返回字段：

```json
{
  "base_currency": "GBP",
  "quote_currency": "USD",
  "requested_base": "GBX",
  "requested_quote": "USD",
  "rate": 0.01,
  "rate_date": "2026-12-15",
  "source": "auto:test",
  "derivation": "identity",
  "path": ["GBP"],
  "stale": false,
  "age_days": 1,
  "max_stale_days": 7,
  "warnings": ["GBX 已按 1/100 GBP 归一化"]
}
```

### 2.1 接入现有资产账务

- 记账凭证、跨币种转账与保险缴费的原币折 CNY 查询改用 `latestFxRateResolved`（内部调用 FXResolver），因此自动获得：
  - 历史日期最近可用汇率；
  - 反向/传递推导；
  - `GBp/GBX` 归一化；
  - 与 `ResolveFxRate` 一致的口径。
- 若某币种确实无可用汇率，仍按既有 `ErrMissingFxRate` 语义返回。

---

## 3. 测试状态（2026-12-16）

- 已通过：`go test -short ./internal/services/marketdata ./zzz/asset ./zzz/ia/quote ./zzz/ia`、`go build ./...`。
  - 注册表优先级/启用/禁用排序、健康快照；
  - 独立断路器：达到阈值 open、冷却期内拒绝调用、冷却后 half_open 探测成功恢复 closed；
  - FX 直接/反向/传递（USD→EUR via CNY）、过期族标与缺汇率；
  - GBp/GBX 归一化、identity/交叉/小币种换算数学关系；
  - 资产 FX Provider 默认列表、健康与更新接口（服务层）；
  - IA quote Provider 优先级/fallback/健康。
- 已更新 `TestSyncFxRatesPostgres` 的模拟主源覆盖默认币种，避免部分覆盖时触发真实外部源请求；2026-12-16 网络恢复后该 PG 测试通过（65.1s，含三源全部失败保留旧汇率与 Provider fallback 场景）。
- 本地新增：`TestFxProviderConfigPersistsViaConfigCenter`（使用存储记忆体验证保存后新实例加载保留启用/优先级与操作人历史）与 `TestFxProviderConfigSaveFailureRollsBack`（保存失败回滚内存配置），`go test -short ./zzz/asset` 通过。
- 生产验收（2026-12-17）：最新版已部署；`/zzz-asset/fx-rates/providers` 返回 open-er-api/sina/frankfurter，`/zzz-ia/quotes/providers` 返回 eastmoney/tencent/fund；`/zzz-asset/fx-rates/resolve` USD→CNY 6.71186（direct）、GBX→CNY 归一化 GBP 并返回警告；市场数据源页面（含 Provider 弹窗持久化提示）与 viewer 只读回归通过。生产环境未重启验证 `system_config` 持久化加载（本地单测覆盖，避免在验收窗口修改生产 Provider 配置）。
- FX 解析结果按请求实时读取（不缓存，避免手动汇率更新后被旧值遮蔽）；汇率来源已随记录保存在 `zzz_asset_fx_rate.note`（`manual` / `auto:*`）。
- 前端页面（本地实现）：`Go-Frontend-Core` 新增「市场数据源」页面（路由 `/modules/zzz/marketdata`，侧边栏配置迁移至 v9）：FX Provider 健康/熔断/成功失败统计展示与启用/优先级调整（按 `asset.fx.update` 显隐）、IA 行情 Provider 健康只读展示、FX 解析器表单与结果解释（请求/归一化币种、推导方式、路径、来源、汇率日期、过期与最大过期天数、警告）；IA 汇率页新增「数据源与解析」入口；本地 `npm run typecheck`、`npm run build`（14.91s，1600 modules）通过；真实页面联调与权限验收待网络恢复后执行。

## 4. 说明

- 本模块仅吸收 Wealthfolio 的可解释数据质量/统一数据源思想，不引入其 SQLite/本地优先数据层、桌面 Addon SDK 或券商聚合架构。
- FX Provider 启用/优先级通过配置中心 `system_config` 持久化，重启后保持；配置中心不可用时降级进程内配置。行情（quote）Provider 当前按默认优先级/启用状态注册，仅提供只读健康快照。
