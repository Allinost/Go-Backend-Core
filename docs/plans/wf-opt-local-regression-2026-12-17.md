# WF-OPT 本地回归记录（WFO-33，2026-12-17）

> 环境：本地 Windows 工作区，开发库 `10.144.144.10:58432` 网络中断（未执行 PG 集成测试）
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
| PG 集成测试 | 需要 `TEST_DATABASE_URL` | 待执行（网络中断） | 待执行清单见第 3 节 |
| 真实页面回归 | 需要可达后端/前端环境 | 待执行（网络中断） | 前端任务 WFO-05/13/19/22/24/27/30、WFO-11 绩效归因面板、WFO-15 标的规范化编辑、WFO-10 指标质量展示、WFO-14/16 市场数据源页面、WFO-32 可观测性页面、WFO-08/09 备份与恢复演练页面及 WFO-31 集成动作目录已完成本地实现，仍需真实页面验证与 PG 联调 |
| 生产恢复演练 | 生产维护窗口 | 待执行 | 使用 `production-backup-restore-drill-template.md` |
| 真实券商对账单 | 真实文件/数据 | 待执行 | 同花顺/渤海/中金样例仍待补测 |

---

## 3. PG / 生产待执行清单

### 3.1 开发库迁移

- `039_ia_transfer.sql`
- `040_goals.sql`
- `041_rebalance.sql`
- `042_rebalance_draft.sql`
- `043_budget_plan.sql`
- `044_observability.sql`

（`038_ia_lot.sql` 已在 2026-12-17 应用开发库，`TestFIFOLotsAndBackfillPostgres` 已通过 58.06s。）

### 3.2 待执行 PG 用例

| 用例 | 包 | 说明 |
|---|---|---|
| `TestCostMethodsCorporateActionsTransferPostgres` | `zzz/ia` | WFO-18 成本法/公司行动/账户转移 |
| `TestGoalsCRUDValuationProjectionPostgres` | `zzz/goals` | WFO-20/21 目标 CRUD/估值/投影/访问范围 |
| `TestWealthOverviewAggregationPostgres` | `zzz/wealth` | WFO-23 统一财富总览/去重对账 |
| `TestRebalanceProfilesAndTargetsPostgres` | `zzz/rebalance` | WFO-25 配置模型与目标权重 |
| `TestRebalanceWorksheetDraftPostgres` | `zzz/rebalance` | WFO-26 工作表/CSV/草案 |
| `TestBudgetGroupPlanAndInsightsPostgres` | `zzz/asset` | WFO-28/29 预算组/计划/覆盖/支出洞察 |
| `TestObservabilitySnapshotPostgres` | `zzz/observability` | WFO-32 可观测性快照/告警状态 |

执行约定：`TEST_DATABASE_URL=...`，使用 `-p 1` 顺序执行并给足 timeout（每个包会创建临时 schema 重放全部迁移）；修复失败后回写各模块文档与 `docs/testing/finance-uat/README.md`。

### 3.3 生产更新与验收

- 按 `docs/plans/prod-update-runbook-2026-12-16.md` 执行冷备份、拉取、构建、迁移、重启、接口验收、FIFO 回填、Webhook 标签配置与 `UATPROD-` 写入验收清理。
- 生产项目管理 WF-OPT 任务状态与日志回写（不提前标记 done）。

---

## 4. 真实页面回归待办（WFO-33 / 前端任务）

- WFO-05 健康中心前端页面与总览健康卡片（前端本地实现 `971c02e`，跳转映射修复 `eb10b6f`）
- WFO-13 导入待复核前端页签与处理流程（前端本地实现 `631c348`）
- WFO-19 批次 API 前端成本批次 Tab（前端本地实现 `2e0da37`）
- WFO-22 Goals 前端页面与资产/退休联动（前端本地实现 `c823df7`）
- WFO-24 统一财富总览 Dashboard 与下钻（前端本地实现 `820a309`）
- WFO-27 配置目标与再平衡前端三步工作区（前端本地实现 `547f7eb`）
- WFO-30 预算与支出洞察前端升级（前端本地实现 `59c1d45`）

均需在真实前后端环境执行页面操作验证（含 4K/移动端视口、控制台错误、`UATPROD-` 数据清理），不能只以本地构建代替。
