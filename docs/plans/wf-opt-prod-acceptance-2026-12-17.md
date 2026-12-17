# WF-OPT 生产发布与验收记录（2026-12-17）

> 环境：生产 `https://go.hailong.site:8408/api/v1`（本机通过 `--resolve go.hailong.site:8408:10.144.144.10` 访问；健康检查显示 PostgreSQL/Redis/RustFS 均 up，`version=release-v0.1.0`）。
> 管理员账号：`goodser-integration`（id=5，admin，通配权限 `*:*`）。
> 规则：生产写入仅使用 `UATPROD-` 前缀测试数据并全部经 API 清理；未直连生产数据库修改业务数据。

## 1. 服务与迁移

- 后端最新代码已上线，健康检查 `/health/health`、`/health/ping` 200。
- 数据库迁移：`/migrate/schema/migrations` 返回 `applied=44`；`038`–`044` 均已应用生效（`/zzz-ia/lots`、Goals/Wealth/Rebalance/预算组/支出洞察/Observability 接口全部 200）。
- 遗留观察：该迁移状态接口因运行容器可见的迁移文件目录仍仅列出 `001`–`027`，返回 `total=27 / pending=-17`（数据库实际 `applied=44`）。不影响当前已应用版本；后续新增迁移前需修复服务器迁移目录挂载/路径，避免新迁移无法通过该接口发现。

## 2. 只读接口验收

全部返回 200：

- `/auth/me`：admin，`*:*`。
- `/financehealth/findings`：8 个分类，当前 `summary` 全 0（无 open finding）。
- `/backup/modules`：11 个模块（asset/auth/development/finance/food/geo/goodser/ia/login3rd/shopchecker/system）。
- `/zzz-ia/analytics/returns`：`data_quality=partial`，`metrics` 含 end/start/net_external_flow/simple_return/money_weighted/xirr。
- `/zzz-ia/analytics/risk`：`data_quality=good`，`metrics` 含 annual_volatility/hhi/max_drawdown/top1_weight/top5_weight/total_value。
- `/zzz-ia/analytics/attribution`：`data_quality=partial`、`method=multi_currency_exposure_attribution_v1`，`total_pnl_cny=117931.4`；分项+残差恒等式差值为 0（`residual_exceeded=true`，返回 partial 警告）；已包含 2026-12-17 的 JSONB NULL 修复。
- `/zzz-ia/import/review/batches` 与 `/rows`：200，当前 0 待复核。
- `/zzz-asset/fx-rates/providers`：open-er-api/sina/frankfurter；`/zzz-ia/quotes/providers`：eastmoney/tencent/fund。
- `/zzz-asset/fx-rates/resolve`：USD→CNY `6.71186`（rate_date 2026-12-17，direct，source=open.er-api.com）；GBX→CNY 归一化为 GBP 并返回警告「GBX 已按 1/100 GBP 归一化」。
- `/zzz-ia/assets`：返回 `canonical_ticker/mic/asset_class/region`；空 `provider_symbols` 按 `omitempty` 省略（非空覆盖映射在创建/更新后返回）。
- `/zzz-asset/reconciliation`：含 `metrics`（linked/matched/diff/missing/asset_total/ia_total/difference），`linked_count=1 / diff_count=1 / missing_count=0`，`data_quality=partial`。
- `/zzz-wealth/overview`：`total_assets=130354.6`、`total_liabilities=0`、`net_worth=130354.6`，其中资产 50 + 投资 130304.6 口径一致，`data_quality=good`。
- `/zzz-asset/spending-insights?months=6&top_n=10`：200，`as_of_month=2026-12`，月度趋势 6 项。
- `/zzz-observability/status`：`status=ok`；`/metrics` 返回 `go_backend_core_observability_*` Prometheus 文本（1633 bytes）；`/alerts` 200。
- `/scheduler/tasks`：8 个 active 任务，包含 `observability_alert_scan`（interval 15m）。
- `/integration/actions`：共 110 个动作，包含 `finance.health.*`、`goals.*`、`wealth.*`、`rebalance.*`、`backup.*`、`observability.*`。

## 3. FIFO 批次回填

- `POST /zzz-ia/tasks/backfill-lots`：`accounts_processed=0, assets_processed=0, lots=0, validated=true, errors=[]`（当前生产无成本法账户/交易数据，校验逻辑正常）。
- `GET /zzz-ia/lots?page=1&page_size=5` 返回 200 及 `summary` 结构。

## 4. `UATPROD-` 写入验收与清理

用于验证的前缀：`UATPROD-20261217-1282`。

- **Goals**：创建 `UATPROD-` 目标 id=1 → `PUT /shares` 绑定 `UATPROD-` 资产账户 10% 份额（current_value=1000、progress=1%、shares=1）→ `/projection?months=12`（conservative/base/optimistic 三情景、4 个里程碑）→ `/export.csv`（3233 bytes，`text/csv`）→ 删除目标。
- **再平衡**：创建 `UATPROD-` 配置模型 id=1 → 目标权重 60/40（2 项）→ `worksheet?as_of=2026-12-17`（3 行、total_value_cny=140354.6、3 项超阈值）→ `worksheet.csv`（387 bytes，`text/csv`）→ 创建草案 id=1（payload 快照存在）→ 列表/详情 → 删除草案与配置模型。
- **预算组**：创建 `UATPROD-` 支出分类 id=60 → 预算组 id=1 → 分类项（item id=1，默认 1000）→ `plan?period_key=2026-12`（effective=1000.0000）→ 单月覆盖 1200（effective=1200.0000）→ 复制到 2027-01（copied=1，含覆盖）→ 清除 2027-01 覆盖（has_override=false）→ 删除预算组与分类。
- **资产账户**：创建 `UATPROD-` 账户用于 Goals 份额后删除。
- **MCP**：创建 `owner:read` OpenClaw API Key（id=14）→ `POST /integration/mcp` `tools/list` 返回 55 个工具（含 `goals_list`、`wealth_overview`、`observability_status`、`backup_modules_list` 等）→ `tools/call` 调用 `wealth_overview` 成功（`isError=false`）→ 删除 API Key。
- **清理复核**：`UATPROD-20261217-1282` 在 goals/rebalance/accounts/categories/budget-groups/api-keys 残留均为 0；清理后再次确认无 `UATPROD-` 前缀残留。

## 5. 备份导出与恢复 dry-run 演练

- `POST /backup/exports`（`modules=["auth"]`）创建任务 id=1，轮询至 `status=success`：
  - `manifest_key=backup/exports/1/manifest.json`
  - `data_key=backup/exports/1/data.json`
  - `checksum=014168cc08424ae247443c217f80e0e49e76ff0696d1d55fa4e4ee1d90083b95`
  - `total_tables=6`、`total_rows=323`、`total_size=58124`
- `POST /backup/restore/dry-run` 使用上述 manifest：`report.ok=true`、`checksum_verified=true`、`migration_compatible=true`、`warnings=[]`。
- 说明：本次为 auth 模块级导出+dry-run 演练；全量导出（`modules:[]`）建议在维护窗口执行并记录产物清理。

## 6. Webhook 告警通道配置与验证

- 通过 `PUT /webhook/configs/818834cb-dc00-4899-b4f0-d783c5fb6d50` 为生产 `Gogs` 飞书 Webhook 增加标签 `["scheduler","observability"]`（该配置原 tags 为空）。
- `POST /webhook/send`（`tags=["scheduler","observability"]`, `source=wfopt-accept`, 标题「WF-OPT 运维告警通道验收」，内容 `UATPROD-WEBHOOK-TEST`）：`success=1, failed=0`，投递日志 id=120 状态 `success`，`last_success_at=2026-12-17T13:48:31.805328+08:00`。
- `POST /zzz-observability/alerts/scan`：`scanned=0, alerts_sent=0, skipped=0, failed=0, no_webhook_target=false`；当前无待发送告警。
- 注：该 Webhook 的 `last_error` 仍保留 2026-12-16 的历史 DNS 报错字段（测试发送已成功，未清除旧 last_error 字段）。

## 7. 生产前端真实页面回归

通过 Chrome Headless（`--host-resolver-rules="MAP go.hailong.site 10.144.144.10"` + `--ignore-certificate-errors`）连接生产前端：

- **管理员 `goodser-integration`**：16 个页面 × 390×844 / 1366×768 / 3840×2160 = 48 次检查全部通过：无缺失文案、无控制台错误、无接口 4xx/5xx、无页面横向溢出；覆盖财务健康、成本批次、导入待复核、绩效归因、标的规范化、指标质量、理财目标、财富总览、再平衡、市场数据源及 Provider 弹窗（持久化提示）、可观测性、备份与恢复演练、资产 IA 对账、预算规则/预算组/支出洞察、集成动作目录、仪表盘卡片。
- **viewer 权限**：临时用户 `UATPROD-VIEWER-86930725`（角色 viewer，34 个只读权限；缺失只读权限 0、意外写权限 0）：
  - 直接调用写接口（Goal/Budget/Account/Profile 创建）全部返回 403；
  - 页面检查 10 个页面全部无控制台/接口错误；写操作按钮（立即检查/新建目标/新建配置模型/立即扫描告警/调整/新建预算组/回填并校验批次）均不显示；`/modules/zzz/backup` 管理员路由被重定向至 `/dashboard`；
  - 验收后 `DELETE /auth/users/11` 返回 200，`/auth/users?search=UATPROD` 总数 0。
- 证据输出：`.tmp/wfopt-prod-page-verify/`（管理员结果与截图）、`.tmp/wfopt-prod-viewer/`（viewer 结果与截图）、`.tmp/wfopt-prod-accept-result.json`、`.tmp/wfopt-prod-webhook-result.json`。

## 8. 仍待补做/非阻塞项

- 真实券商对账单样例（同花顺/渤海/中金）导入验证：缺少真实脱敏文件，仍待提供。
- 专用 SQL/XSS 扫描器未接入（已做代码审查与构建检查，建议后续接入专用扫描）。
- 生产全量导出（`modules:[]`）建议在维护窗口执行；本次完成 auth 模块导出+dry-run。
- 服务器迁移目录挂载/路径需修正，使 `/migrate/schema/migrations` 能列出完整迁移文件（当前 DB 已 applied=44，但接口仅列 001–027 文件）。
- 本次未对生产业务数据执行财务健康 dismiss/fix 写操作（当前 findings=0），PG 回归已覆盖；未对生产 IA 账户执行真实成本法/转移写操作（PG 回归已覆盖）。

## 9. 生产项目管理同步与合并后复验

- 已通过生产 API 将 WF-OPT 里程碑 `WFO-01..WFO-34` 全部任务状态与验收日志更新为 `done`（日志包含本轮生产验收证据、遗留非阻塞项说明）。
- 服务器同期拉取的并行提交 `667a85f feat(finance): 完善流水余额回写、期初持仓与现金联动` 已合并到本地 `feature-V3`；本地重新执行 `go vet ./...` 与 `scripts/wfopt-local-verify.ps1` 通过（`wfopt local verify ok`，前端 build 15.50s）。
- 本轮文档收尾提交：`8bf694e docs(prod): record complete WF-OPT production acceptance and close tasks`（已推送 `feature-V3`）。
