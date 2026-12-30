# IA 全市场筛选快照 Eastmoney 阻断降级与缓存（2026-12-30）

## 1. 现状与根因

- 生产诊断：Eastmoney `push2.eastmoney.com` TLS/证书正常，但 `/api/qt/*` 请求连接被上游关闭/EOF；多 IP、HTTP/1.1、换 UA/Referer 均失败，非代码缺陷。
- 个股实时行情：`quote.Registry` 已配置 `eastmoney`（priority 10）→ `tencent`（20）→ `fund`（30）并用共享 `marketdata.Registry` 管理优先级/启用/独立断路器；腾讯使用独立 `fallbackClient`，东财熔断时腾讯仍正常（生产 `tencent` successes=8/failures=0，`eastmoney` half_open failures=4）。
- 全市场筛选快照：`zzz/ia/screening.go` 之前只依赖 Eastmoney `clist/get`，连接失败后 `eastmoney_screen.go` 还会用同一被阻断主机 `stock/get` 逐只兜底，放大请求；内存缓存在 TTL 过期后直接丢弃旧数据导致 stale 兜底实际不生效；启动 `warmScreenCache` 失败输出 `zzz-ia: 快照缓存预热失败`；无持久化 last-good，重启后无缓存。

## 2. 方案

### 2.1 可插拔快照 Provider

- `zzz/ia/quote/eastmoney_screen.go` 新增 `ScreenProvider` 接口与 `EastmoneyScreenProvider`（`Name()` / `FetchSnapshot(ctx, pages)`），`FetchStockSnapshot` 保留兼容并委托其执行。
- 移除 clist 失败后对同一 Eastmoney 主机的单股 fallback 请求风暴；失败直接返回错误交上层缓存降级。
- 腾讯实时行情/K 线继续作为个股与 K 线 fallback，不作为全市场筛选取代（无可直接替代的合规全量列表接口，不引入新密钥/未授权抓取）；全市场未来可通过 `ScreenProvider` 插件扩展并受 `providers` 优先级控制。

### 2.2 last-good 缓存与降级（无新迁移）

- 新增 `zzz/ia/screen_snapshot_cache.go`：
  - 内存状态 + 本地文件 `data/ia_screen_snapshot.json`（默认，容器 `./data:/app/data` 已持久化；无需新增 PG 表/迁移），成功刷新时写临时文件并 `rename` 原子替换。
  - 新鲜 TTL 默认 `10m`；stale 最大年龄默认 `72h`（周末容错）。
  - 命中新鲜缓存直接复用；上游失败且 last-good 在 `stale_ttl` 内返回数据并标记 `stale=true/degraded=true`、`source=memory_cache|file_cache`、`provider`、`age_seconds`、`fetched_at`、`fallback_reason`。
  - 从未成功或缓存超过 `stale_ttl` 返回 `source=degraded_empty/degraded=true` 与明确错误（后台预热仅 Warn 结构化降级日志，不阻塞启动；定时选股刷新失败保留 `zzz_ia_insight_snapshot` 已成功快照的既有策略不变）。
  - 失败冷却默认 `1m`：冷却期内不重复请求上游；`refreshMu` 串行刷新避免并发打爆。
  - 结构化日志字段：`provider`、`source`、`stale`、`age`/`age_seconds`、`fallback_reason`、`error`、`rows`；预热输出单条 Info/Warn 摘要，避免 Error 风暴。
  - 运行计数（requests/live_success/live_failures/cache_hits/stale_served/degraded_empty/cooldown_skips）与状态接口 `GET /api/v1/zzz-ia/screen/snapshot/status`。
  - 筛选响应（`DynamicPotentialResp`/`QualityStockResp`）新增 `snapshot` 元数据字段。

### 2.3 配置开关（均有默认值，生产无需新 env）

`config.yaml` / `APP_MARKETDATA_IA_SCREEN_*` 映射（`internal/config` 新增 `MarketDataConfig.IAScreen`）：

| 配置 | 默认 | 说明 |
|---|---|---|
| `marketdata.ia_screen.eastmoney_enabled` | `true` | Eastmoney 快照源开关 |
| `marketdata.ia_screen.providers` | `["eastmoney"]` | 数据源优先级列表 |
| `marketdata.ia_screen.cache_file` | `data/ia_screen_snapshot.json` | 本地 last-good 文件 |
| `marketdata.ia_screen.ttl` | `10m` | 新鲜缓存 TTL |
| `marketdata.ia_screen.stale_ttl` | `72h` | stale 最大可用年龄 |
| `marketdata.ia_screen.failure_cooldown` | `1m` | 上游失败后的重试冷却 |
| `marketdata.ia_screen.warm_pages` | `2` | 启动预热页数 |

未配置 `marketdata.ia_screen` 时由 `IAScreenConfig.WithDefaults()` 补齐默认值，兼容现有部署。生产 `release/config.yaml` 未修改。

## 3. 代码与测试

- 代码：`internal/config/config.go`、`config.yaml`、`zzz/ia/quote/eastmoney_screen.go`、`zzz/ia/screen_snapshot_cache.go`、`zzz/ia/screening.go`、`zzz/ia/service.go`、`zzz/ia/model.go`、`zzz/ia/module.go`、`zzz/ia/handler.go`。
- 测试：
  - `zzz/ia/screen_snapshot_cache_test.go`：成功刷新并持久化、TTL 命中、Eastmoney 失败使用内存/文件 stale、stale 过期与从未成功空快照降级、预热降级、冷却恢复、禁用/优先级、并发安全、筛选响应元数据。
  - `zzz/ia/quote/provider_health_test.go`：Eastmoney 失败时 Tencent fallback 与健康统计不受影响。
  - `internal/config/marketdata_config_test.go`：默认配置兼容。
- 验证命令：
  - `gofmt -w` 相关 Go 文件
  - `GOTOOLCHAIN=auto GOPROXY=off GOFLAGS=-buildvcs=false go test ./internal/services/marketdata/... ./internal/config ./zzz/ia/quote/... ./zzz/ia/...`
  - 并发/竞态专项：`GOTOOLCHAIN=auto GOPROXY=off GOFLAGS=-buildvcs=false go test -race ./zzz/ia -run 'TestScreenSnapshotCache|TestWarmScreenCache|TestQualityStockScreenIncludesSnapshotMeta'`

## 4. 生产部署后预期验证点（未在本次部署）

1. 启动日志出现 `zzz-ia: 快照缓存预热降级`（Eastmoney 仍阻断且无 last-good 时）或 `预热完成`，无 `Error` 级 `快照缓存预热失败` 风暴。
2. `GET /api/v1/zzz-ia/screen/snapshot/status` 返回 `source/provider/stale/age_seconds/fallback_reason` 与计数；冷却期内 `cooldown_skips` 增长而 `live_failures` 不持续增长。
3. 待 Eastmoney 恢复或模拟成功时，响应 `source=live`、`stale=false`，`data/ia_screen_snapshot.json` 更新（检查 `fetched_at`/`rows`）。
4. 重启后若本地 last-good 存在于 `stale_ttl` 内，状态显示 `source=file_cache`、`stale=true`（超过 TTL）或在 TTL 内直接复用。
5. `GET /api/v1/zzz-ia/quotes/providers` 显示 `tencent` successes 增长、failures 保持 0，验证个股/持仓/定投行情不受筛选快照阻断影响。
6. 筛选页 `GET /screen/dynamic-potential`、`/screen/quality-stocks` 在已有成功快照时继续返回旧快照（`status=success`），定时刷新失败不覆盖空数据。

## 5. 未解决风险

- Eastmoney 仍阻断时，无历史 last-good 的首次启动会降级为空快照（页面可能显示无数据，直到上游恢复或缓存生成）；这是明确降级而非假数据。
- 本地文件缓存依赖单实例与 `data` 卷持久化；多实例各自缓存不一致（当前部署单实例，文档已注明 at-most-once 限制）。
- 腾讯没有合规的全市场筛选列表替代，全市场筛选质量在 Eastmoney 长期阻断期间只能依赖 last-good/stale 或空快照；未来需接可插拔合规数据源。
- 实际生产部署及真实上游恢复/阻断验证未执行（本任务不部署、不提交）。
