# WF-OPT 本地回归记录（WFO-33，2026-12-17）

> 环境：本地 Windows 工作区；2026-12-17 网络恢复后开发库 `10.144.144.10:58432` 可连通，已完成迁移 039–044 与全部待跑 PG 用例；生产 API 可通过 `10.144.144.10:8408`（SNI `go.hailong.site`）访问，但生产仍运行旧版本且本机无服务器 SSH/部署通道（10.144.144.10:8222 不可达），生产部署/验收保持待执行。
> 后端基线：`3fced98` 及后续提交，本轮本地完善 `3a9b4f3`；前端 `Go-Frontend-Core`：`6117dda` 及本轮 `f561581`（含 WFO-19 成本批次 Tab、WFO-13 导入待复核 Tab、WFO-22 理财目标页面、WFO-24 财富总览与仪表盘卡片、WFO-30 预算组/支出洞察页面、WFO-05 财务健康页面/仪表盘健康卡片/跳转映射修复、WFO-27 资产再平衡三步工作区、WFO-11 绩效归因解释面板、WFO-15 标的 canonical 元数据编辑与 K 线 provider symbol 覆盖、WFO-10 指标质量契约展示（IA 收益/风险 + 资产 IA 对账）、WFO-14/16 市场数据源页面与 FX Provider 配置持久化、WFO-32 可观测性页面、WFO-08/09 备份与恢复演练页面、WFO-31 集成动作目录页签本地实现）；NKUI：`ae0dbe1`（含此前基础组件修复及运行时主题/新增组件；已同步主前端 `styles/_tokens.scss`/`_theme.css` 的 blur/radius/fill 运行时变量，未修改 NKUI）
> 说明：仅记录本地已实际执行并通过的项目；PG/真实页面/生产演练未执行项均保持待执行。

---

## 1. 本地执行脚本

新增 `scripts/wfopt-local-verify.sh`（Git Bash/Linux）与 `scripts/wfopt-local-verify.ps1`（Windows PowerShell），用于离线环境一键验证：

```bash
./scripts/wfopt-local-verify.sh
```

```powershell
powershell -ExecutionPolicy Bypass -File scripts/wfopt-local-verify.ps1
```

包含：
1. `go build ./...`
2. `go test -short -count=1 -p 1 -timeout 600s ./...`
3. 如存在相邻前端仓库：`npm run typecheck`、`npm run build`

---

## 2. 本地执行结果

| 项目 | 命令 | 结果 | 备注 |
|---|---|---|---|
| 后端构建 | `go build ./...` | 通过 | 多轮模块新增后均复验 |
| 后端全量 short 测试 | `go test -short -p 1 -timeout 600s ./...` | 通过 | 全仓库所有包均 ok，无失败/跳过失败；含新增 `zzz/goals`、`zzz/wealth`、`zzz/rebalance`、`zzz/observability`、`zzz/asset`、`internal/modules/backup` 等包 |
| 前端类型检查 | `npm run typecheck` | 通过 | 新增 WFO-19 成本批次 Tab、WFO-13 导入待复核 Tab、WFO-22 理财目标页面、WFO-24 财富总览页面与仪表盘卡片、WFO-30 预算组/支出洞察、WFO-05 财务健康页面与仪表盘健康卡片、WFO-27 资产再平衡三步工作区（API/类型/路由/侧边栏 v8 迁移）、财务健康跳转映射修复、WFO-11 绩效归因解释面板、WFO-15 标的 canonical 元数据编辑、WFO-10 指标质量展示、WFO-14/16 市场数据源页面（v9 迁移）、WFO-32 可观测性页面（v10 迁移）、WFO-08/09 备份与恢复演练页面（v11 迁移）及 WFO-31 集成动作目录页签后均复跑通过（NKUI 并行修复期间曾短暂报 `Tabs.vue` TS2345，随后已恢复正常） |
| 前端构建 | `npm run build` | 通过（12.06s） | 本轮同步 NKUI 运行时主题变量（blur/radius/fill）并更新 FX Provider 持久化提示后 1624 modules transformed；首次构建曾因主前端 `_tokens.scss` 缺少 NKUI 新增 `$nk-blur-md` 等变量失败，仅同步主前端样式后通过（未改 NKUI）；资产 IA 对账质量展示后 1620 modules transformed；集成动作目录页签后 12.87s/1608 modules；WFO-08/09 备份页面后 17.99s/1608 modules；WFO-32 可观测性页面后 14.54s/1604 modules；WFO-14/16 市场数据源页面后 14.91s/1600 modules；WFO-10 指标质量展示后 11.95s/1596 modules；WFO-15 标的 canonical 编辑后 11.72s/1593 modules；WFO-11 绩效归因面板后 15.44s/1593 modules；财务健康跳转映射修复后 17.13s/1590 modules；WFO-27 修改后 13.82s/1590 modules；WFO-05 修改后 13.27s/1586 modules；WFO-30 修改后 12.39s/1582 modules；WFO-24 修改后 12.84s/1575 modules；WFO-22 修改后 13.61s/1571 modules；WFO-13 修改后 12.31s/1567 modules；WFO-19 修改后 10.32s/1564 modules；基础基线 22.16s/1561 modules；仅既有 chunk >500kB 提示，无构建失败 |
| 后端 `zzz/ia` 短测 | `go test -short ./zzz/ia` | 通过 | WFO-19 批次 API 增强（账户/标的名称、筛选 summary）后复跑；本轮新增 `TestKlineSecidCandidatesProviderOverride`（K 线 eastmoney 覆盖优先/多候选/去重/默认映射回退/非标准市场）后复跑通过 |
| 后端 `zzz/asset` 短测 | `go test -short ./zzz/asset` | 通过 | 本轮新增 `TestFxProviderConfigPersistsViaConfigCenter`、`TestFxProviderConfigSaveFailureRollsBack`（FX Provider 配置持久化与保存失败回滚）后复跑通过 |
| 本地文档/代码一致性检查 | 静态核对 | 已更新 | 清理/更新文档中的过期限制：K 线 provider 覆盖已实现、FX Provider 配置持久化、IA 批次覆盖 FIFO/LIFO/HIFO 与公司行动、asset 账户/鉴权/回收站已接入说明、servicenav 前端已完成、IA 导入待复核前端已实现 |
| 后端静态检查 | `go vet ./...` | 通过 | 本轮全仓库无 vet 告警；本轮新增/修改模块 `gofmt -l` 无输出（`zzz/asset` 既有文件未格式化未触碰） |
| 前端 WFO-05/13/19/22/24/27/30 页面 | 真实页面操作 | 待执行（网络中断） | 本地仅完成 typecheck/build，未做真实页面验证与 PG 联调 |
| 本地验证脚本（最终复跑） | `powershell -ExecutionPolicy Bypass -File scripts/wfopt-local-verify.ps1` | 通过（`wfopt local verify ok`） | 本轮完成 K 线 provider 覆盖、FX Provider 配置持久化、主前端 NKUI 主题变量同步与文档更新后复跑：`go build ./...` 与 `go test -short -count=1 -p 1 -timeout 600s ./...` 全部包通过；前端 `npm run typecheck` 通过；前端 `npm run build` 通过（11.70s，1624 modules）；`go vet ./...` 通过；本轮新增/修改 Go 文件 `gofmt -l` 干净；未修改 NKUI。此前 NKUI `d1a5b99` 基线复跑脚本通过（12.82s/1620 modules）作为历史记录保留。 |
| 开发库迁移 | migrate `SchemaMigrator.ApplyAll` | 通过 | 2026-12-17 网络恢复后 `gobackendcore._migrations` 从 38 应用 039–044，最大版本 44、total_applied=44（036/037 并行迁移保留） |
| PG 集成测试（7 个待跑用例） | `TEST_DATABASE_URL=... go test -count=1 -p 1 -run ...` | 通过 | IA 成本法/转移 + FIFO 回归：`./zzz/ia` 170.3s；goals 61.9s；wealth 52.4s；rebalance-profiles 54.3s；rebalance-worksheet 56.4s；asset budget 59.2s；observability 54.7s。修复 4 个测试 raw SQL `?` 占位符为 `$1/$2`；修复预算组测试 rollover 结转预期（清除覆盖后有效预算 1000+1200=2200） |
| PG 包级回归 | `go test -count=1 -p 1 ./zzz/{goals,wealth,rebalance,asset,observability,financehealth} ./internal/modules/backup ./zzz/ia` | 通过 | 完整包耗时：goals 57.8s、wealth 55.5s、rebalance 106.9s、asset 884.2s、observability 51.7s、financehealth 62.2s、backup 51.7s、ia 567.0s；另新增 `TestAttributionLatestFullSnapshotNullJSONBPostgres` 53.0s 通过 |
| 真实页面回归（本地，连接已迁移开发库） | Chrome CDP `scripts`（`.tmp/wfopt-page-verify.js`） | 通过 | 2026-12-17 本地后端+前端 dev server：16 个页面（财务健康、成本批次、导入待复核、绩效归因、标的规范化、指标质量、理财目标、财富总览、再平衡、市场数据源及调整弹窗、可观测性、备份恢复演练、资产 IA 对账、预算规则/预算组/支出洞察、集成动作目录、仪表盘卡片）× 390×844 / 1366×768 / 3840×2160 视口全部无缺失文案、无控制台错误、无接口 4xx/5xx、无页面横向溢出；截图与结果在 `.tmp/wfopt-page-verify/`；详细记录见 [`wf-opt-page-regression-2026-12-17.md`](wf-opt-page-regression-2026-12-17.md) |
| 真实页面回归发现的缺陷 | 归因接口 `GET /zzz-ia/analytics/attribution` | 已修复 | 开发库历史快照 `by_type/by_currency` 为 NULL 时 `COALESCE(jsonb, '')` 触发 `invalid input syntax for type json` 500；改为 `COALESCE(col::text, '')` 并新增 PG 回归用例，本地页面回归复跑通过 |
| 生产只读接口检查（恢复后） | curl（`--resolve go.hailong.site:8408:10.144.144.10`） | 部分通过/版本未更新 | `/health/ping`、`/auth/me`、`/financehealth/findings`、`/backup/modules`、`/zzz-ia/analytics/{returns,risk,attribution}`、`/import/review/batches`、`/fx-rates/providers`、`/quotes/providers`、`/fx-rates/resolve`、`/zzz-ia/assets`、`/zzz-asset/reconciliation`、`/integration/actions` 均 200；`/zzz-ia/lots`、`/zzz-goals`、`/zzz-wealth/overview`、`/zzz-rebalance/profiles`、`/zzz-asset/budget-groups`、`/zzz-asset/spending-insights`、`/zzz-observability/status|metrics` 均 404（生产仍为旧版本）；`/migrate/schema/migrations` total=27、applied=37、pending=-10（服务器迁移目录仅含 001–027），调度任务无 `observability_alert_scan` |
| 真实页面回归 | 需要可达后端/前端环境 | 待执行（网络中断） | 前端任务 WFO-05/13/19/22/24/27/30、WFO-11 绩效归因面板、WFO-15 标的规范化编辑、WFO-10 指标质量展示、WFO-14/16 市场数据源页面、WFO-32 可观测性页面、WFO-08/09 备份与恢复演练页面及 WFO-31 集成动作目录已完成本地实现，仍需真实页面验证与 PG 联调 |
| 生产恢复演练 | 生产维护窗口 | 待执行 | 使用 `production-backup-restore-drill-template.md` |
| 真实券商对账单 | 真实文件/数据 | 待执行 | 同花顺/渤海/中金样例仍待补测 |

---

## 3. PG / 生产待执行清单

### 3.1 开发库迁移（已完成）

- 2026-12-17 已应用：`039_ia_transfer.sql`、`040_goals.sql`、`041_rebalance.sql`、`042_rebalance_draft.sql`、`043_budget_plan.sql`、`044_observability.sql`；`gobackendcore._migrations` max_version=44。
- 历史：`038_ia_lot.sql` 已应用，`TestFIFOLotsAndBackfillPostgres` 已通过 58.06s（本轮回归也通过）。

### 3.2 PG 用例（本轮已执行通过）

| 用例 | 包 | 结果 |
|---|---|---|
| `TestCostMethodsCorporateActionsTransferPostgres` | `zzz/ia` | 通过（与 FIFO 回归合计 170.3s） |
| `TestFIFOLotsAndBackfillPostgres` | `zzz/ia` | 通过 |
| `TestGoalsCRUDValuationProjectionPostgres` | `zzz/goals` | 通过（完整包 57.8s） |
| `TestWealthOverviewAggregationPostgres` | `zzz/wealth` | 通过（完整包 55.5s） |
| `TestRebalanceProfilesAndTargetsPostgres` | `zzz/rebalance` | 通过（完整包 106.9s） |
| `TestRebalanceWorksheetDraftPostgres` | `zzz/rebalance` | 通过 |
| `TestBudgetGroupPlanAndInsightsPostgres` | `zzz/asset` | 通过（完整包 884.2s） |
| `TestObservabilitySnapshotPostgres` | `zzz/observability` | 通过（完整包 51.7s） |
| `TestAttributionLatestFullSnapshotNullJSONBPostgres`（新增回归） | `zzz/ia` | 通过（53.0s） |

### 3.3 生产更新与验收（2026-12-17 已完成）

生产已运行最新代码（前后端含 NKUI），数据库迁移 applied=44；本轮通过生产 API 与真实页面完成全套验收，详细记录见 [`wf-opt-prod-acceptance-2026-12-17.md`](wf-opt-prod-acceptance-2026-12-17.md)：

- 只读接口：`/auth/me`、financehealth/backup/returns/risk/attribution/import review/providers/fx resolve/assets/lots/goals/wealth/rebalance/budget/insights/observability/metrics/alerts/integration actions 全部 200；scheduler 含 `observability_alert_scan`。
- FIFO 回填：`POST /zzz-ia/tasks/backfill-lots` 返回 `validated=true, errors=[]`（当前无批次法账户）。
- `UATPROD-` 写入验收（前缀 `UATPROD-20261217-1282`）：Goals 创建/份额/投影/CSV/删除；再平衡配置/目标/工作表/CSV/草案/删除；预算分类/预算组/分类项/覆盖/复制/清除/删除；MCP owner:read Key tools/list 55 工具 + tools/call `wealth_overview` 成功；全部经 API 清理，残留 0。
- 备份演练：auth 模块导出任务 id=1 success（6 表/323 行/58124 bytes），restore dry-run `ok=true / checksum_verified=true / migration_compatible=true`。
- Webhook：Gogs 飞书配置添加标签 `["scheduler","observability"]`，`POST /webhook/send` 实测 `success=1`（投递日志 id=120 success）；`/zzz-observability/alerts/scan` 执行成功（当前无告警）。
- 前端真实页面：管理员 16 页面 × 390/1366/3840 全通过；viewer 权限用户（UATPROD-VIEWER-86930725，已删除）10 页面只读/按钮隐藏/写接口 403/备份管理员路由重定向全部通过。
- 遗留观察：`/migrate/schema/migrations` 因服务器迁移目录挂载仍只列出 001–027 文件（`total=27/applied=44/pending=-17`），不影响已应用 038–044，但后续新迁移前需修复；真实券商对账单与专用 SQL/XSS 扫描仍待补做；全量导出建议维护窗口执行。

---

## 4. 真实页面回归待办（WFO-33 / 前端任务）

- WFO-05 健康中心前端页面与总览健康卡片（前端本地实现 `971c02e`，跳转映射修复 `eb10b6f`）
- WFO-13 导入待复核前端页签与处理流程（前端本地实现 `631c348`）
- WFO-19 批次 API 前端成本批次 Tab（前端本地实现 `2e0da37`）
- WFO-22 Goals 前端页面与资产/退休联动（前端本地实现 `c823df7`）
- WFO-24 统一财富总览 Dashboard 与下钻（前端本地实现 `820a309`）
- WFO-27 配置目标与再平衡前端三步工作区（前端本地实现 `547f7eb`）
- WFO-30 预算与支出洞察前端升级（前端本地实现 `59c1d45`）

2026-12-17 已在本地后端（连接已迁移开发库）+ 本地前端 dev server + Chrome CDP 完成上述页面及 WFO-10/11/14/15/16/31/32/08/09 共 16 个页面在 390×844 / 1366×768 / 3840×2160 三种视口的真实页面操作检查，全部无缺失文案、控制台错误、接口错误与页面横向溢出；生产前端仍为旧版本，上线部署后仍需在生产环境执行含权限/`UATPROD-` 清理的最终验收。
