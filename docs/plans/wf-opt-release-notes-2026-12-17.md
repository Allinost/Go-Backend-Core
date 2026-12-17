# WF-OPT（Wealthfolio 对标优化）发布说明与风险记录（2026-12-17）

> 分支：`Go-Backend-Core` `feature-V3`
> 当前发布代码基线：`8e8d132` + 本地完善 `3a9b4f3` + 归因/测试修复 `4452b37`（前端 `Go-Frontend-Core` 基线 `f561581`；文档基线 `b95d4ec`，后续文档提交后以最新文档头为准）
> 关联：`docs/plans/wf-opt-progress-2026-12-16.md`、`docs/plans/prod-update-runbook-2026-12-16.md`、`docs/testing/finance-uat/README.md`

---

## 1. 已实现范围（代码已完成，待网络恢复后执行 PG/生产验收）

| 任务 | 能力 | 迁移 | 关键提交 |
|---|---|---|---|
| WFO-01..04/06/07 | 财务健康中心：12 个检查器、findings/dismissals/fix、`finance.health.*` 权限 | `032_finance_health.sql` | `9d3eb8b` |
| WFO-05（本地） | 前端财务健康中心页面与仪表盘健康摘要卡片（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `971c02e` |
| WFO-08/09 | 备份导出 manifest/checksum/异步任务、只读恢复 dry-run、演练模板；前端「备份与恢复演练」页面（本地 typecheck/build 通过，真实页面/生产演练待网络恢复） | `033_backup_job.sql` | `8e6dae1`、前端 `edf8043` |
| WFO-10 | 统一指标质量契约 `MetricResult`（value/data_quality/warnings/na_reason/as_of/method）；前端收益率/风险页与资产 IA 对账卡片展示指标质量与窗口/回撤明细（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | `03aa3cd`、前端 `b42698a`、`6117dda` |
| WFO-11 | 绩效归因与多币种 FX 拆分、残差容差警告；前端「绩效归因」解释面板（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | `0e0311d`、前端 `34da102` |
| WFO-12 | IA 导入待复核队列、逐行宽松解析、确认/忽略/修正重导 API | `034_ia_import_review.sql` | `8ac6157` |
| WFO-13（本地） | 前端「导入待复核」页签、复核操作（确认/忽略/修正重导）、导入结果 `batch_id/pending_review` 与跳转（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `631c348` |
| WFO-14/16 | 统一 marketdata Provider 注册表/FXResolver（历史/反向/传递/最近/GBp-GBX）；FX Provider 启用/优先级通过配置中心 `system_config`（`marketdata.fx.providers`）持久化并启动加载，失败回滚；前端「市场数据源」页面展示 Provider 健康与 FX 解析并提示持久化（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | `2328b46`、前端 `50b9fe1`、本轮本地完善 |
| WFO-15 | 资产 canonical ticker/MIC/asset_class/region/provider_symbols、Provider symbol override（含 K 线 eastmoney secid 覆盖与默认映射回退）、手动 FX 优先；前端标的编辑页支持规范化字段与 Provider 覆盖（本地 typecheck/build 通过，真实页面待网络恢复） | `035_ia_asset_canonical.sql` | `8ba9a01`、前端 `546ca0f`、本轮本地完善 |
| WFO-17 | 成本批次 FIFO、`GET /lots`、`POST /tasks/backfill-lots`（PG 已通过 58.06s） | `038_ia_lot.sql` | `809cb01`、`44b12e7` |
| WFO-19（本地） | 批次 API 返回账户/标的名称与筛选 summary；前端新增「成本批次」Tab（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 后端本次增强提交、前端 `2e0da37` |
| WFO-18 | LIFO/HIFO/WAC、拆股/送转/DRIP、账户间证券转移 `POST /transfers` | `039_ia_transfer.sql` | `ce858fe` |
| WFO-20/21 | Goals 目标/账户份额估值、三情景投影、里程碑、CSV 导出 | `040_goals.sql` | `969d240` |
| WFO-22（本地） | 前端理财目标页面：列表/CRUD、份额估值编辑、三情景投影曲线与里程碑、CSV 导出（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `c823df7` |
| WFO-23 | 统一财富总览聚合、关联 IA 包装账户去重、对账差异、dataquality | 无 | `d7905c8` |
| WFO-24（本地） | 前端财富总览页面与仪表盘卡片、关联对账/投资账户/指标质量下钻（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `820a309` |
| WFO-25/26 | 资产分类字段、配置模型与目标权重、再平衡工作表/草案/CSV | `041_rebalance.sql`、`042_rebalance_draft.sql` | `eb1afd4`、`09a4547` |
| WFO-27（本地） | 前端资产再平衡三步工作区：配置模型 CRUD、目标权重编辑/校验、工作表/CSV/草案快照（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `547f7eb` |
| WFO-28/29 | 预算组/默认月度计划/单月覆盖/rollover/复制、支出洞察 API | `043_budget_plan.sql` | `5288a0a` |
| WFO-30（本地） | 前端预算 Tab 升级：预算组月度计划/分类项/单月覆盖/复制月份与支出洞察页签（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | 前端 `59c1d45` |
| WFO-31 | 27 个 MCP/OpenClaw 集成动作（health/goals/wealth/rebalance/observability/backup），复用作用域/幂等/审计；前端集成管理新增「动作目录」页签（本地 typecheck/build 通过，真实页面待网络恢复） | 无 | `4ee55a6`、前端 `ff9ad13` |
| WFO-32 | 可观测性状态/指标/告警扫描（Webhook tag=`observability`，12h 冷却）、15m 调度任务；前端「可观测性」页面展示状态/告警/指标并支持手动扫描（本地 typecheck/build 通过，真实页面待网络恢复） | `044_observability.sql` | `8e8d132`、前端 `7175d6f` |
| WFO-33（本地） | 本地构建/short 全量回归、前端 typecheck/build、验收清单与脚本 | 无 | 本次收尾提交 |
| WFO-34 | 发布说明、风险登记、迁移/验收/回滚手册、PM 写入清单 | 无 | 本次收尾提交 |

### 1.1 明确不吸收

- 不引入 SQLite/Tauri/本地优先/离线同步架构
- 不用 Activity 单表模型替代复式凭证账本
- 不引入 Addon SDK
- 不自建云端券商聚合/券商直连
- 保留 Go 模块化单体、PostgreSQL/Redis/RustFS、复式凭证、RBAC 主体隔离、MCP/OpenClaw 权限与审计

---

## 2. 迁移清单与线上注意

- WF-OPT 新增文件：`032`、`033`、`034`、`035`、`038`、`039`、`040`、`041`、`042`、`043`、`044`
- 环境库已占用并行迁移编号（仓库外）：`036_ia_account_fee_rates.sql`、`037_ia_position_import_and_cash_link.sql`，因此 Lot 迁移顺延为 `038`；开发库当前已应用 038，生产尚未部署 039–044。
- 生产执行迁移前必须按 `prod-update-runbook-2026-12-16.md` 做冷备份并确认服务器 `migrations/postgres` 目录完整（生产 `/migrate/schema/migrations` 曾仅列出 001–027 文件，需在重启新二进制后确认接口返回包含 032–044）。
- 迁移后需检查 `_migrations` 最大版本 ≥ 44，并确认 032/033/034/035/038/039/040/041/042/043/044 均已应用。
- 生产部署后需执行 `POST /zzz-ia/tasks/backfill-lots` 并检查 `validated=true/errors=[]`。

---

## 3. 发布后验收命令摘要

完整命令见 `docs/plans/prod-update-runbook-2026-12-16.md`；核心只读检查：

```bash
curl -fsS http://127.0.0.1:29090/api/v1/health/health
curl -fsS -H "$AUTH" "$BASE/auth/me"
curl -fsS -H "$AUTH" "$BASE/financehealth/findings"
curl -fsS -H "$AUTH" "$BASE/backup/modules"
curl -fsS -H "$AUTH" "$BASE/zzz-asset/fx-rates/providers"
curl -fsS -H "$AUTH" "$BASE/zzz-ia/quotes/providers"
curl -fsS -H "$AUTH" "$BASE/zzz-ia/analytics/attribution"
curl -fsS -H "$AUTH" "$BASE/zzz-ia/lots?page=1&page_size=5"
curl -fsS -H "$AUTH" "$BASE/zzz-goals?page=1&page_size=5"
curl -fsS -H "$AUTH" "$BASE/zzz-wealth/overview"
curl -fsS -H "$AUTH" "$BASE/zzz-rebalance/profiles?page=1&page_size=5"
curl -fsS -H "$AUTH" "$BASE/zzz-asset/budget-groups"
curl -fsS -H "$AUTH" "$BASE/zzz-asset/spending-insights?months=6&top_n=10"
curl -fsS -H "$AUTH" "$BASE/zzz-observability/status"
curl -fsS -H "$AUTH" "$BASE/zzz-observability/metrics"
curl -fsS -H "$AUTH" "$BASE/integration/actions"
```

写入类验收仅允许 `UATPROD-` 前缀测试数据，并在验收后通过 API 清理；不得在生产直连数据库修改业务数据。

---

## 4. 风险登记

| 编号 | 风险 | 影响 | 当前缓解 / 待办 | 责任/触发 |
|---|---|---|---|---|
| R-01 | 已关闭：开发库与生产库迁移至 44；全部 PG 用例、本机真实页面与生产真实页面（管理员 16 页面 ×3 视口 + viewer 权限）通过；`UATPROD-` 写入验收清理残留 0 | 无（生产已验收） | 见 `docs/plans/wf-opt-prod-acceptance-2026-12-17.md` | 已完成 |
| R-02 | 环境库存在仓库外迁移 036/037；生产 `/migrate/schema/migrations` 因目录挂载仍只列出 001–027（返回 total=27/applied=44/pending=-17） | 不影响已应用 038–044，但后续新迁移前可能无法通过接口发现完整文件 | 数据库实际 applied=44 已核验；建议运维修正服务器迁移目录挂载/工作目录后再新增迁移；不要覆盖 036/037 | 运维待修正 |
| R-03 | 已关闭：生产 `Gogs` 飞书 Webhook 已配置标签 `["scheduler","observability"]`，`POST /webhook/send` 实测 success=1（投递日志 id=120）；告警扫描当前无待发送项 | 无（历史 last_error 字段保留 2026-12-16 DNS 旧记录不影响本次成功投递） | 后续按需观察真实失败告警投递 | 已完成 |
| R-04 | 已关闭：WFO-05/13/19/22/24/27/30 等前端页面已部署生产，管理员 16 页面 × 390/1366/3840 与 viewer 10 页面权限回归全部通过（无控制台/接口错误/横向溢出） | 无 | 见 `docs/plans/wf-opt-page-regression-2026-12-17.md` | 已完成 |
| R-05 | 真实券商对账单（同花顺/渤海/中金）、真实附件引用、专用 SQL/XSS 扫描未完成 | 无法确认真实数据兼容性与专用安全扫描覆盖 | 保持为后续待办；构造样例/导入测试已覆盖基础路径，本轮 viewer/权限与本地页面回归已通过 | 待提供样本 |
| R-06 | 已部分关闭：生产 auth 模块导出任务 id=1 success（6 表/323 行/58124 bytes）+ restore dry-run ok/checksum/migration 兼容通过；全量导出（modules:[]）建议维护窗口执行 | 全量数据规模/时长未实测 | auth 模块演练已验证导出/校验链路；维护窗口补全量导出 | 维护窗口 |
| R-07 | 原 code 仓库存在无关未提交状态（删除 OpenResty 配置、IA 两个文件行尾、`.tmp/`、`easytier-panic.log`） | 误提交会污染发布内容 | 所有提交均显式指定路径；发布前 `git status --short` 核对，避免 `git add -A` | 发布前 |
| R-08 | 新模块接口未经过生产真实页面回归，前端依赖字段可能与最终响应存在细节差异 | 页面接入返工 | 新接口响应结构均有文档与单测；生产只读验收先用 API 校验字段后再接前端 | 前端联调 |
| R-09 | 本地已关闭：`NKUI` 已提交至 `ae0dbe1`（含基础组件修复、运行时主题与新增高级组件）；主前端原 `_tokens.scss` 缺少 NKUI 新增 `$nk-blur-md` 等变量曾导致构建失败 | 后续 NKUI 再变更时需重跑前端验证 | 未对 NKUI 做修改；已在主前端 `Go-Frontend-Core` 同步 `_tokens.scss`/`_theme.css` 的 radius/blur/fill 运行时变量（带 fallback），`npm run typecheck`、`npm run build`（12.06s，1624 modules）通过；发布前需以最终提交重跑一次验证 | 前端本地验证 |

---

## 5. 回滚与发布前检查

- 发布前：冷备份（`pg_dump`）并记录 SHA256；记录当前后端/前端提交与迁移版本；确认生产工作区与运行镜像/二进制来源。
- 迁移仅新增表/字段/索引，未修改既有业务数据；回滚优先切回上一版本二进制，不删除新增表/字段（向后兼容），如需回滚数据库使用发布前冷备份恢复并评估新增数据丢失。
- 部署顺序：拉取 `feature-V3` → 构建后端 → 执行迁移（032–044）→ 重启后端 → 健康/只读接口验收 → 执行 FIFO 批次回填 → 按需配置 Webhook 标签 `observability` 并验收告警 → 前端页面回归（网络恢复后）。
- 发布后：将本地已验证项与生产验收结果同步到生产项目管理 WF-OPT 任务；未经验收项不得标记完成。

---

## 6. 生产项目管理同步状态

- 2026-12-17 网络恢复期间已写入：WFO-01/02/03/04/06/08/09/10/11/12/14/15/16 → `review`；WFO-07/17 → `doing`。
- 2026-12-17 网络恢复后完成开发库迁移/PG/本地页面回归；随后服务器完成最新前后端拉取重启，生产迁移 applied=44、接口/`UATPROD-` 写入验收/备份 dry-run/MCP/Webhook 标签/管理端与 viewer 真实页面全部通过，已通过生产 API 将已验证任务状态与日志更新（含 `done`）。生产验收报告：`docs/plans/wf-opt-prod-acceptance-2026-12-17.md`。
