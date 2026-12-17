# WF-OPT 服务器/网络恢复后待办清单（2026-12-17）

> 用途：集中记录所有必须依赖服务器端网络/生产窗口才能完成的事项；本地已执行项见 `docs/plans/wf-opt-local-regression-2026-12-17.md`。
> 规则：不提前标记未验证项为完成；生产写操作仅使用 `UATPROD-` 前缀测试数据并经 API 清理；生产不直连数据库改业务数据。
> 当前代码基线：`8e8d132`；文档/本地收尾：`e318054`。最新 `feature-V3` 以实际远端 HEAD 为准。

---

## 2026-12-17 第二轮：业务融合与 Webhook 路由修复（本地完成，生产待部署）

> 后端 `2c9e98c`、前端 `65a5f4c`。本轮生产**尚未部署**，不要在生产验收中标记为已上线。

- 业务模块融合与子 Tab 重组：Goals/Wealth/FinanceHealth/Rebalance 嵌入资产管理页 4 组导航 Tab；MarketData 嵌入投资分析「数据与任务 → 市场数据源」；Observability 嵌入 `/ops/status?tab=observability`；Backup 嵌入 `/ops/maintenance?tab=backup`；Hosts 增加系统可观测性/备份恢复快捷入口；侧边栏 `CONFIG_VERSION=12`，旧独立路由全部重定向。
- IA 定时快照：新增迁移 `045_ia_insight_snapshot.sql` 与 `zzz_ia_insight_refresh`（cron `0 50 16 * * *`，timeout 600s）；选股/指数/买卖建议 GET 只读缓存（pending/快照时间/错误），`POST /zzz-ia/tasks/refresh-insights` 手动刷新，失败保留既有成功快照；前端三页仅首次加载缓存，筛选全本地，无刷新按钮。
- Webhook 路由修复：新增 `internal/modules/webhook/routing.go` 标签常量；IA 到期/价格/风险告警分别带 `ia` + `maturity_alert`/`price_alert`/`risk_alert`，不再空 Tags 广播全部活跃 Webhook；调度/可观测性同步常量；全仓内部发送调用点审计通过。
- 前端主题兼容：同步 NKUI `0923df8` 新增 `_tokens.scss`/`_theme.css` 变量，未修改 NKUI 仓库。
- 本地验证：`go vet ./...`、`go test -short -count=1 -p 1 ./...` 通过；`TestInsightSnapshotRoundTripPostgres` PG 60.0s 通过；开发库迁移 45/45；本地 16:50 自然调度成功（4/4），手动刷新失败保留快照行为通过；真实页面 14 用例 × 390/1366/3840 全通过（`.tmp/wfopt-refactor-verify/`）；前端 typecheck/build 通过（1634 modules，16.72s）。
- 文档：`docs/plans/gbc-module-architecture-plan-2026-12-17.md`、`docs/plans/wf-opt-restructure-and-insight-cache-2026-12-17.md`、`docs/plans/wf-opt-notification-routing-2026-12-17.md`；测试矩阵 WFO-BE-92..95。
- 生产待办：部署代码、修正迁移目录并应用 045、确认 `zzz_ia_insight_refresh` 任务、配置 IA Webhook 标签、生产真实页面（含 viewer 权限）复验。详见 `wf-opt-restructure-and-insight-cache-2026-12-17.md` 第 4 节。

---

## 0. 执行顺序总览

> 2026-12-17 最终进度：开发库迁移 039–044、全部 PG 用例/完整包回归、本机真实页面回归均通过；服务器已拉取最新前后端（含 NKUI）并重启，生产数据库 applied=44，生产 API 与真实页面全套验收通过（详见 `docs/plans/wf-opt-prod-acceptance-2026-12-17.md`）。剩余非阻塞项：真实券商对账单（缺真实脱敏文件）、专用 SQL/XSS 扫描、生产全量导出（维护窗口）、服务器迁移目录挂载修正（当前接口仅列 001–027 文件但 DB applied=44）。

1. 确认开发库与生产网络可达（已完成；生产本机通过 `--resolve go.hailong.site:8408:10.144.144.10` 访问）
2. 开发库补执行迁移 `039`–`044` → 运行待跑 PG 用例 → 回写文档（已完成，max_version=44）
3. 生产拉取构建、迁移至 44、重启 → 健康/只读接口验收（已完成）
4. 生产 FIFO 回填（`validated=true, errors=[]`）+ Webhook 标签 `scheduler`/`observability` 配置与实测发送（已完成）
5. 前端生产真实页面管理员/viewer 回归（已完成，16 页面 × 3 视口 + viewer 10 页面/权限/清理）
6. 生产项目管理 WF-OPT 任务状态/日志回写（已完成）
7. 真实券商对账单、专用安全扫描、全量导出演练（待执行/建议维护窗口）

---

## 1. 开发库网络恢复后（PG 验证）—— 2026-12-17 已完成

### 1.1 补执行迁移（已完成：039–044 已应用，max_version=44）

```powershell
$env:DEV_DB_URL='postgres://GoBackendCoreDev:GoBackendCoreDev@10.144.144.10:58432/GoBackendCoreDev?sslmode=disable'
# 使用 migrate 工具或本地临时脚本按版本执行 039–044：
# 039_ia_transfer.sql
# 040_goals.sql
# 041_rebalance.sql
# 042_rebalance_draft.sql
# 043_budget_plan.sql
# 044_observability.sql
```

检查 `gobackendcore._migrations` 最大版本 ≥ 44，且上述文件均已应用；注意环境库已存在并行迁移 `036_ia_account_fee_rates.sql`、`037_ia_position_import_and_cash_link.sql`，不要覆盖或重复编号。

### 1.2 PG 用例清单（本轮已全部执行通过）

```powershell
$env:TEST_DATABASE_URL='postgres://GoBackendCoreDev:GoBackendCoreDev@10.144.144.10:58432/GoBackendCoreDev?sslmode=disable'
```

需使用 `-p 1` 顺序执行并给足 timeout（临时 schema 全量重放迁移）：

| 命令/用例 | 关联任务 | 结果记录位置 |
|---|---|---|
| `go test -count=1 -p 1 -timeout 300s -run TestCostMethodsCorporateActionsTransferPostgres ./zzz/ia` | WFO-18 | `docs/modules/ia/10-cost-methods-and-transfer.md`、测试矩阵 |
| `go test -count=1 -p 1 -timeout 300s -run TestFIFOLotsAndBackfillPostgres ./zzz/ia` | WFO-17 回归 | `docs/modules/ia/09-lots.md` |
| `go test -count=1 -p 1 -timeout 300s -run TestGoalsCRUDValuationProjectionPostgres ./zzz/goals` | WFO-20/21 | `docs/modules/goals/index.md`、测试矩阵 |
| `go test -count=1 -p 1 -timeout 300s -run TestWealthOverviewAggregationPostgres ./zzz/wealth` | WFO-23 | `docs/modules/wealth/index.md`、测试矩阵 |
| `go test -count=1 -p 1 -timeout 300s -run TestRebalanceProfilesAndTargetsPostgres ./zzz/rebalance` | WFO-25 | `docs/modules/rebalance/index.md` |
| `go test -count=1 -p 1 -timeout 300s -run TestRebalanceWorksheetDraftPostgres ./zzz/rebalance` | WFO-26 | `docs/modules/rebalance/index.md` |
| `go test -count=1 -p 1 -timeout 300s -run TestBudgetGroupPlanAndInsightsPostgres ./zzz/asset` | WFO-28/29 | `docs/modules/asset/09-budget-planning-insights.md` |
| `go test -count=1 -p 1 -timeout 300s -run TestObservabilitySnapshotPostgres ./zzz/observability` | WFO-32 | `docs/modules/observability/index.md` |

可考虑补充完整包回归：`./zzz/ia`、`./zzz/goals`、`./zzz/wealth`、`./zzz/rebalance`、`./zzz/asset`、`./zzz/observability`、`./zzz/financehealth`、`./internal/modules/backup`。

### 1.3 修复与文档回写

- 任一用例失败：修复代码/迁移后重新验证；结果同步到对应模块文档、`docs/testing/finance-uat/README.md`、`docs/plans/wf-opt-progress-2026-12-16.md`
- 更新 `docs/plans/wf-opt-release-notes-2026-12-17.md` 中风险 R-01 与验证状态

---

## 2. 生产部署与验收（窗口操作）

按 `docs/plans/prod-update-runbook-2026-12-16.md` 执行，核心事项：

1. 维护窗口前检查 `/health/health`、`/health/ping`，记录版本/uptime
2. **冷备份**：`pg_dump -Fc` 并记录 SHA256，确认非空
3. 拉取 `feature-V3`，构建 `bin/server`/`bin/v3admin`
4. 确认服务器 `migrations/postgres` 目录完整（含 032–044，环境另有 036/037）
5. 执行迁移接口 `POST /api/v1/migrate/schema/migrate`：
   - 期望 files 包含 `032_finance_health.sql`、`033_backup_job.sql`、`034_ia_import_review.sql`、`035_ia_asset_canonical.sql`、`038_ia_lot.sql`、`039_ia_transfer.sql`、`040_goals.sql`、`041_rebalance.sql`、`042_rebalance_draft.sql`、`043_budget_plan.sql`、`044_observability.sql`
   - 注意：此前生产 `/migrate/schema/migrations` 仅列出 001–027，重启新二进制后必须核对接口包含完整迁移文件，再核对 `_migrations` 最大版本 ≥ 44
6. 重启后端并检查模块日志：`financehealth`、`backup`、`goals`、`wealth`、`rebalance`、`observability` 初始化
7. 只读验收：
   - `/auth/me` 权限集合（含 `finance.health.*`、`goals.*`、`wealth.read`、`rebalance.*`、`observability.read`、`asset.budget.*` 等）
   - `/financehealth/findings`、`/backup/modules`
   - `/zzz-asset/fx-rates/providers`、`/zzz-ia/quotes/providers`、`/zzz-asset/fx-rates/resolve`
   - `/zzz-ia/analytics/returns`、`/risk`、`/attribution`、`/import/review/batches`
   - `/zzz-ia/assets`、`/zzz-ia/lots`、`/zzz-asset/reconciliation`
   - `/zzz-goals`、`/zzz-wealth/overview`、`/zzz-rebalance/profiles`、`/zzz-rebalance/profiles/:id/worksheet`
   - `/zzz-asset/budget-groups`、`/zzz-asset/spending-insights`
   - `/zzz-observability/status`、`/alerts`、`/metrics`（Prometheus 含 `go_backend_core_observability_*`）
   - `/integration/actions`（应含新增 27 个 actions，含 observability.status/scan）
8. `POST /zzz-ia/tasks/backfill-lots`：检查 `validated=true && errors=[]`，再查 `/zzz-ia/lots?page=1&page_size=5`
9. 调度任务检查：应包含 `observability_alert_scan`（active，15m）以及既有 7 个 active 任务；检查当日执行日志
10. 生产写入验收（仅 `UATPROD-` 前缀，经 API 清理）：
    - 目标 Goals：创建/份额/投影/CSV/删除
    - 配置模型与再平衡：创建/目标/工作表/CSV/草案/删除
    - 预算组：创建/分类项/单月覆盖/计划/复制/删除
    - 财务健康：只读 findings；如需验证 dismiss/fix 只针对测试数据并避开真实业务
    - 集成动作：验证 API Key `owner:read` 的 MCP `tools/list`、`tools/call` 及动作审计日志；写动作仅测试数据
    - 清理后复查 `UATPROD-` 残留为 0
11. 生产 Webhook 配置：
    - 为调度失败告警接收渠道添加标签 `scheduler`
    - 为可观测性告警接收渠道添加标签 `observability`
    - 调用 `POST /zzz-observability/alerts/scan` 验证投递与 `/zzz-observability/alerts` 的 `webhook_sent/last_sent_at`；无生产真实异常时可通过测试场景或仅验证只读状态，避免误报真实业务
12. 失败时按 runbook 回滚（切回上一版本二进制；数据库按冷备份恢复并评估新增数据）

---

## 3. 前端剩余任务与真实页面回归

需实现/接入并在真实页面验证（含 390×844、1366×768、4K 关键视口、控制台错误、网络 4xx/5xx、`UATPROD-` 清理）：

| 任务 | 内容 | 依赖接口 | 本地状态 |
|---|---|---|---|
| WFO-05 | 健康中心前端页面与总览健康卡片 | `/financehealth/findings`、`/run`、`/dismissals`、`/dismiss`、`/fix` | 本地已实现 `971c02e` + 跳转映射修复；待真实页面验收 |
| WFO-13 | 导入待复核前端页签与处理流程 | `/zzz-ia/import/review/*`、导入响应 `batch_id/pending_review` | 本地已实现 `631c348`；待真实页面验收 |
| WFO-19 | 批次 API 前端成本批次 Tab | `/zzz-ia/lots`、`/zzz-ia/tasks/backfill-lots` | 本地已实现 `2e0da37` + 后端字段增强；待真实页面验收 |
| WFO-22 | Goals 前端页面与资产/退休联动 | `/zzz-goals/*`、`/projection`、`/export.csv` | 本地已实现 `c823df7`；待真实页面验收 |
| WFO-24 | 统一财富总览 Dashboard 与下钻 | `/zzz-wealth/overview` | 本地已实现 `820a309`；待真实页面验收 |
| WFO-27 | 配置目标与再平衡前端三步工作区 | `/zzz-rebalance/profiles*`、`/worksheet`、`/worksheet.csv`、`/drafts` | 本地已实现 `547f7eb`；待真实页面验收 |
| WFO-30 | 预算与支出洞察前端升级 | `/zzz-asset/budget-groups*`、`/spending-insights` | 本地已实现 `59c1d45`；待真实页面验收 |

前端页面完成后需重新 `npm run typecheck`、`npm run build`，部署前端并按真实页面操作验收，记录结果与截图/日志。

本地进展：前端待办 WFO-05/13/19/22/24/27/30 已全部完成本地实现，后续在 NKUI 并行修复期间复跑 `npm run typecheck`、`npm run build` 均通过（`Go-Frontend-Core`：WFO-19 `2e0da37`、WFO-13 `631c348`、WFO-22 `c823df7`、WFO-24 `820a309`、WFO-30 `59c1d45`、WFO-05 `971c02e` 及跳转修复提交、WFO-27 `547f7eb`）；所有真实页面操作回归、UATPROD/测试数据联调与权限显隐验收仍待网络恢复后执行。

---

## 4. 生产项目管理（PM）状态回写

- 2026-12-17 已写入：WFO-01/02/03/04/06/08/09/10/11/12/14/15/16 → `review`；WFO-07/17 → `doing`。
- 网络恢复后待补写（按实际验证结果，不提前 done）：
  - WFO-17 → `review`（PG 已通过，待生产部署/回填）
  - WFO-18/20/21/23/25/26/28/29/31/32 → `doing`
  - WFO-19/22/24/27/30/33/34 按实际状态与验证范围更新
  - 上述任务补写进度日志（实现内容、本地验证、待网络验证项）
- 使用生产管理员账号登录后调用 `/api/v1/developmentmanager/tasks/:id/status` 与 `/logs`；不要使用 `UATPROD-` 前缀修改真实项目任务数据。

---

## 5. 其它待执行验证

- 市场数据源真实环境验证：`PUT /zzz-asset/fx-rates/providers/:name` 后重启后端确认配置从 `system_config`（`marketdata.fx.providers`）加载保持（验收后还原默认优先级/启用状态）；IA 定投标的配置 `provider_symbols.eastmoney` 覆盖后验证定投模拟/MA 技术标志 K 线按覆盖 secid 拉取
- 真实券商对账单导入（同花顺/渤海/中金，严格脱敏，不上传真实账号隐私）
- 生产备份导出 + 恢复 dry-run 演练（模板 `docs/plans/production-backup-restore-drill-template.md`），记录 manifest/checksum/dry-run report
- SQL/XSS 专项扫描与安全回归（如有真实附件文件引用一并验证）
- 前端生产真实账号回归（管理员 + viewer 权限按钮显隐）
- 生产 Webhook 失败告警实际投递验证（标签 `scheduler`）
- 检查生产 `zzz_ia_import_row` 待复核数据与生产业务数据质量（只读诊断；修复走业务 API 或明确数据修复脚本审批）
