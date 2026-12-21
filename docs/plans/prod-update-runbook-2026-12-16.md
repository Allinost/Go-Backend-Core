# 生产更新执行手册（WF-OPT 第一阶段，2026-12-16）

> 适用仓库：`Go-Backend-Core`（分支 `feature-V3`）
> 代码提交基线：`c25cd73`（本次更新包含 `9d3eb8b`、`8e6dae1`、`03aa3cd`、`0e0311d`、`8ac6157`、`2328b46`、`8ba9a01`、`809cb01`、`ce858fe`、`969d240`、`d7905c8`、`eb1afd4`、`09a4547`、`4ee55a6`、`5288a0a`、`8e8d132`、`4d350cc`、`c25cd73` 及后续文档提交）
> 前端：`Go-Frontend-Core` 已包含本地 WFO-19「成本批次」Tab、WFO-13「导入待复核」Tab、WFO-22「理财目标」页面、WFO-24「财富总览」页面/仪表盘卡片、WFO-30 预算组/支出洞察升级、WFO-05「财务健康」页面/仪表盘健康卡片、WFO-27「资产再平衡」三步工作区、WFO-11「绩效归因」解释面板、WFO-15 标的 canonical 元数据编辑、WFO-10 指标质量契约展示、WFO-14/16「市场数据源」页面、WFO-32「可观测性」页面与 WFO-08/09「备份与恢复演练」页面（`2e0da37`、`631c348`、`c823df7`、`820a309`、`59c1d45`、`971c02e`、`547f7eb`、跳转修复 `eb10b6f`、绩效归因 `34da102`、标的规范化 `546ca0f`、指标质量 `b42698a`、市场数据源 `50b9fe1`、可观测性 `7175d6f`、备份页面 `edf8043`、集成动作目录 `ff9ad13`，NKUI `d1a5b99` 基线下 typecheck/build 通过（12.82s，1620 modules）；页面真实操作待联调验收）；`NKUI` 基线 `d1a5b99`（基础组件修复已提交；并行工作区仍有新增组件 WIP，发布前以最终提交为准），前端构建需使用对应版本组件库。部署前端前需确认后端 `c25cd73` 已上线（lots/import review/Goals/Wealth/预算组与支出洞察/financehealth/rebalance/attribution/marketdata/observability/backup 接口与前端页面配套）；前端侧边栏配置版本升至 v11，旧配置会自动迁移并加入「理财目标」「财富总览」「财务健康」「资产再平衡」「市场数据源」「可观测性」菜单（「备份与恢复演练」仅管理员可见）。
> 说明：以下步骤按 `deploy/runtime` 无镜像 Compose 编排编写；如生产使用 `release/` 预编译编排，可将构建产物替换为对应挂载目录，迁移与验收命令相同。
> 发布说明与风险登记：[wf-opt-release-notes-2026-12-17.md](wf-opt-release-notes-2026-12-17.md)
> 本地离线验证脚本：`scripts/wfopt-local-verify.sh`；本地回归记录：[wf-opt-local-regression-2026-12-17.md](wf-opt-local-regression-2026-12-17.md)

## 0. 本次更新内容

| 模块 | 迁移 | 变更 |
|---|---|---|
| 财务健康中心 `zzz/financehealth` | `032_finance_health.sql` | `GET /api/v1/zzz-asset/financehealth/findings`、`POST /run`、`GET /dismissals`、`POST /findings/dismiss`、`POST /findings/fix`；12 个检查器；`finance.health.read/update` 权限 |
| 备份导出与恢复演练 `internal/modules/backup` | `033_backup_job.sql` | `GET/POST /api/v1/backup/modules`、`POST /exports`、`GET /jobs`、`GET /jobs/:id`、`GET /jobs/:id/artifact`、`POST /restore/dry-run`；`ops.backup.read/execute` 权限 |
| 指标质量契约 `internal/pkg/dataquality` | 无 | IA `/analytics/returns`、`/analytics/risk` 与资产 `/reconciliation` 增加 `metrics`、`data_quality`、`warnings`、`as_of`、`method`、`na_reason`、`xirr_window`、`annualized_window`、`drawdown_detail` 等字段 |
| 绩效归因 `zzz/ia/attribution` | 无 | 新增 `GET /api/v1/zzz-ia/analytics/attribution`：投入/取出/划转/净外部流、分红/已实现/未实现/FX/费用/税/残差、分币种敞口与汇率明细、统一 `metrics` 质量契约与残差超限 `partial` 警告 |
| IA 导入待复核 `zzz/ia/import_review` | `034_ia_import_review.sql` | CSV/JSON 导入行级宽松解析，批次与逐行状态落库（原始行/解析告警/复核状态）；新增批次/行查询、确认、忽略、修正重导 API |
| 统一市场数据 `marketdata` + FX 解析 | 无 | 共享 Provider 注册表（优先级/启用/独立断路器/健康状态）；FX 同步与 IA 行情接入 fallback；手动汇率优先；FX 历史/反向/传递/最近可用/GBp/GBX 归一化与过期标记；新增 Provider 健康/更新与汇率解析 API |
| IA 资产主数据规范化 | `035_ia_asset_canonical.sql` | `zzz_ia_assets` 增加 canonical_ticker/MIC/asset_class/region/provider_symbols 并回填；创建/更新自动派生并保留自定义；行情 Provider 支持 symbol override |
| IA 成本批次 Lot | `038_ia_lot.sql` | 新增 `zzz_ia_lot`；FIFO 重放生成/平仓批次与已实现收益；`GET /lots` 与 `POST /tasks/backfill-lots` 回填校验（环境库已有并行 036/037，顺延为 038） |
| IA 成本法扩展/公司行动/账户转移 | `039_ia_transfer.sql` | 成本法支持 wa/wac/fifo/lifo/hifo；送转/拆股批次比例调整、DRIP 批次；交易流水增加 `counter_account_id/transfer_group_id`；新增 `POST /zzz-ia/transfers` 账户间证券转移（配对流水、结转成本、无已实现收益、删除配对恢复） |
| 理财目标 Goals | `040_goals.sql` | 新增 `zzz/goals` 模块（路由 `/api/v1/zzz-asset/goals`）：目标 CRUD、账户份额与资产/IA 账户当前价值计算、三情景储蓄投影/里程碑、CSV 导出；`goals.read/create/update/delete` 权限 |
| 统一财富总览 | 无 | 新增 `zzz/wealth` 模块（路由 `/api/v1/zzz-asset/wealth`）：`GET /overview` 聚合资产账户/独立条目与投资分析账户统一 CNY 口径，关联 IA 包装账户去重、对账差异与 `dataquality` 指标；`wealth.read` 权限 |
| 资产分类与配置再平衡模型 | `041_rebalance.sql` | 资产账户/条目增加 `asset_class`；新增 `zzz/rebalance` 模块（路由 `/api/v1/zzz-asset/rebalance`）：配置模型 CRUD、目标权重全量替换与合计 100% 校验；`rebalance.read/create/update/delete` 权限 |
| 再平衡工作表与草案 | `042_rebalance_draft.sql` | 新增 `zzz_rebalance_draft`；再平衡工作表计算（资产分类聚合/偏离/容忍/买卖建议）、工作表 CSV 导出与草案保存/列表/详情/删除接口 |
| MCP/OpenClaw 新工具与审计 | 无 | 为 financehealth/goals/wealth/rebalance/backup 注册 25 个集成动作（`finance.health.*`、`goals.*`、`wealth.overview`、`rebalance.*`、`backup.*`）；复用集成网关作用域校验、写操作幂等与动作审计日志；详见 `docs/modules/integration/wfo-tools.md` |
| 预算组月度计划与支出洞察 | `043_budget_plan.sql` | 新增预算组/分类项/单月覆盖表；`/zzz-asset/budget-groups*` 预算组 CRUD、分类项、单月覆盖、月度计划结转、复制月份；`GET /zzz-asset/spending-insights` 支出洞察；复用 `asset.budget.*` 权限 |
| 可观测性与告警 | `044_observability.sql` | 新增 `zzz_observability_alert_state` 与 `zzz/observability` 模块（路由 `/api/v1/ops/observability`）：`GET /status`、`GET /alerts`、`POST /alerts/scan`、`GET /metrics`；告警 Webhook 标签 `observability`、12h 冷却去重；注册 `observability_alert_scan` 15m 调度任务与 `observability.status/scan` 集成动作 |
| IA 成本批次 API 增强 + 前端成本批次 Tab（WFO-19） | 无 | `GET /zzz-ia/lots` 增加 `account_name/asset_code/asset_name`，summary 按筛选条件统计；前端 `Go-Frontend-Core` `2e0da37` 新增 IA「成本批次」Tab（筛选/汇总/分页/回填按钮），typecheck/build 通过，真实页面操作联调验收待执行 |
| IA 导入待复核前端页签（WFO-13） | 无 | 前端 `Go-Frontend-Core` `631c348` 在「数据与任务」新增「导入待复核」Tab（批次/状态/账户筛选、复核明细、确认/忽略/修正重导、`duplicate` 提示），导入结果展示 `batch_id/pending_review` 并支持跳转；typecheck/build 通过，真实页面操作联调验收待执行 |
| 理财目标前端页面（WFO-22） | 无 | 前端 `Go-Frontend-Core` `c823df7` 新增 `/modules/zzz/goals` 页面（侧边栏配置 v5 迁移）：目标列表/CRUD/份额估值编辑、三情景投影曲线与里程碑、CSV 导出；typecheck/build 通过，真实页面操作联调验收待执行 |
| 财富总览前端页面与仪表盘卡片（WFO-24） | 无 | 前端 `Go-Frontend-Core` `820a309` 新增 `/modules/zzz/wealth` 页面与仪表盘财富总览卡片（侧边栏配置 v6 迁移）：主体筛选、汇总/拆分、关联对账/投资账户/指标质量下钻；typecheck/build 通过，真实页面操作联调验收待执行 |
| 预算组/支出洞察前端升级（WFO-30） | 无 | 前端 `Go-Frontend-Core` `59c1d45` 升级资产「预算」Tab：预算组月度计划（组 CRUD/分类项/单月覆盖/结转/复制月份）与支出洞察（筛选/汇总/Top 分类/趋势/最大单笔），保留旧版按需加载；typecheck/build 通过，真实页面操作联调验收待执行 |
| 财务健康前端页面与仪表盘卡片（WFO-05） | 无 | 前端 `Go-Frontend-Core` `971c02e` 新增 `/modules/zzz/financehealth` 页面与仪表盘健康摘要卡片（侧边栏配置 v7 迁移）：筛选/汇总/findings 列表/忽略与自动修复/忽略记录；typecheck/build 通过，真实页面操作联调验收待执行 |
| 资产再平衡三步工作区（WFO-27） | 无 | 前端 `Go-Frontend-Core` `547f7eb` 新增 `/modules/zzz/rebalance` 页面（侧边栏配置 v8 迁移）：配置模型 CRUD、目标权重编辑与 100% 校验、工作表计算/CSV、草案保存与快照详情；typecheck/build 通过，真实页面操作联调验收待执行 |

> 本次更新不涉及 Wealthfolio 不建议部分：无 SQLite/Tauri/本地优先、无 Activity 替代复式账本、无 Addon SDK、无自建云端券商聚合。

## 1. 生产执行前检查（维护窗口）

```bash
cd /opt/allinost/Go-Backend-Core
git status --short
# 应为干净工作区；确认当前分支与远端
git branch --show-current
git log --oneline -3
```

确认生产健康状态，并记录当前运行版本作为回滚基线：

```bash
curl -fsS http://127.0.0.1:29090/api/v1/health/ping
curl -fsS http://127.0.0.1:29090/api/v1/health/health
docker compose -f deploy/runtime/docker-compose.yml ps backend
docker compose -f deploy/runtime/docker-compose.yml logs --tail=50 backend
```

### 1.1 迁移前冷备份（必须）

在拉取代码前后、执行迁移前对生产库做一次完整冷备份并记录 SHA256；具体 PG 容器名以 `deploy/runtime/.env` 的 `PG_HOST` 和 `docker ps` 为准（若 `$PG_HOST` 是网络别名而非容器名，替换为实际容器名）。

```bash
cd /opt/allinost/Go-Backend-Core/deploy/runtime
set -a; . ./.env; set +a
BACKUP_DIR="/opt/allinost/Go-Backend-Core/backups/wfopt-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP_DIR"
docker exec "$PG_HOST" pg_dump -U "$PG_USER" -d "$PG_DB" -Fc > "$BACKUP_DIR/pre-wfopt.dump"
sha256sum "$BACKUP_DIR/pre-wfopt.dump" | tee "$BACKUP_DIR/pre-wfopt.dump.sha256"
```

> 备份文件不提交仓库；记录备份路径与 SHA256 到演练报告。确认备份文件非空后再继续。

## 2. 拉取代码与编译后端

```bash
cd /opt/allinost/Go-Backend-Core
git fetch origin feature-V3
git checkout feature-V3
git pull --ff-only origin feature-V3
git log --oneline -34
# 应包含：8e8d132 feat(observability): add unified status metrics and webhook alerts
#         5288a0a feat(budget): add budget groups monthly rollover and spending insights
#         4ee55a6 feat(integration): register finance MCP actions for new modules
#         09a4547 feat(rebalance): add worksheet calculation drafts and CSV export
#         eb1afd4 feat(rebalance): add asset class fields and allocation profile model
#         d7905c8 feat(wealth): add unified wealth overview with deduplication
#         969d240 feat(goals): add goals valuation projections and CSV export
#         ce858fe feat(ia): add LIFO/HIFO/WAC costs, corporate actions and transfers
#         809cb01 feat(ia): add FIFO cost lots and backfill validation
#         8ba9a01 feat(ia): add canonical asset metadata and provider symbol overrides
#         2328b46 feat(marketdata): add shared provider registry and FX resolver
#         8ac6157 feat(ia): add import batch review queue and reimport APIs
#         0e0311d feat(ia): add performance attribution with multi-currency FX split
#         03aa3cd feat(ia): add unified metric data quality contract
#         8e6dae1 feat(backup): add modular export manifest and restore dry-run
#         9d3eb8b feat(financehealth): add finance health center checkers and APIs

cd deploy/runtime
docker compose config >/dev/null
docker compose --profile build run --rm backend-build
ls -lh /opt/allinost/Go-Backend-Core/bin/server /opt/allinost/Go-Backend-Core/bin/v3admin
```

> 前端未变更，不需要 `frontend-build`；如生产有独立前端仓库仍停留在旧版本，不影响本次后端接口兼容。

## 3. 应用数据库迁移

优先在**重启新二进制前**由现有后端调用迁移接口（现有进程按挂载目录读取新迁移文件，032/033 均为新增表/权限结构，低风险）：

```bash
# 先确认服务器仓库迁移目录完整（至少应包含 001..035、038、039；环境已占用 036/037 并行编号）
ls migrations/postgres | tail -n 8
curl -fsS http://127.0.0.1:29090/api/v1/migrate/schema/migrations | head -c 500
# 2026-12-17 检查发现生产该接口仅列出 001..027 文件，说明运行进程的 migrations 目录可能是旧挂载/旧工作目录；
# 若 ls 已有 038 但接口仍只列到 027，先完成第 4 节重启让新二进制挂载/读取最新目录，再执行迁移接口。
curl -fsS -X POST http://127.0.0.1:29090/api/v1/migrate/schema/migrate
# 期望 files 包含 032_finance_health.sql、033_backup_job.sql、034_ia_import_review.sql、035_ia_asset_canonical.sql、038_ia_lot.sql、039_ia_transfer.sql、040_goals.sql、041_rebalance.sql、042_rebalance_draft.sql、043_budget_plan.sql、044_observability.sql
curl -fsS http://127.0.0.1:29090/api/v1/migrate/schema/migrations
```

若现有迁移接口不可用，也可先执行第 4 节重启，再调用同一 `POST /migrate/schema/migrate` 并确认 032/033 已应用。迁移接口在生产仅绑定 `127.0.0.1`，不要直接暴露公网。

## 4. 重启后端并检查模块日志

```bash
cd /opt/allinost/Go-Backend-Core/deploy/runtime
docker compose up -d --force-recreate backend
docker compose ps backend
curl -fsS http://127.0.0.1:29090/api/v1/health/ping
curl -fsS http://127.0.0.1:29090/api/v1/health/health
docker compose logs --tail=120 backend | grep -E 'financehealth|backup:|资产|启动完成|error|ERROR' || true
```

期望日志包含：

- `financehealth: 财务健康中心模块初始化完成`
- `backup: 使用 RustFS 存储导出产物`（若出现未初始化告警，先检查 RustFS 接线，再使用备份接口）
- 健康检查返回 200，PostgreSQL/Redis/RustFS 均为 up。
- 迁移校验：`_migrations` 最大版本不低于 44，且 032/033/034/035/038/039/040/041/042/043/044 均已应用；生产/开发库已存在并行迁移 036_ia_account_fee_rates.sql 与 037_ia_position_import_and_cash_link.sql，请勿覆盖或重复编号。
- WFO-17 上线后执行 FIFO 批次回填并确认校验无错误（如存在特殊公司行为导致校验失败，先记录 errors 再评估修复，不自动改流水）：
  ```bash
  curl -fsS -X POST -H "$AUTH" "$BASE/zzz-ia/tasks/backfill-lots" -o /tmp/ia-backfill-lots.json
  # 检查 validated=true、errors=[]
  curl -fsS -H "$AUTH" "$BASE/zzz-ia/lots?page=1&page_size=5" -o /tmp/ia-lots.json
  ```

## 5. 生产接口验收（先只读，不写业务数据）

准备管理员 token（使用生产管理员账号登录，不在命令行历史或仓库中保存密码）：

```bash
BASE="https://go.hailong.site:8408/api/v1"
# 登录并取得 token 后：
TOKEN="<管理员 access_token>"
AUTH="Authorization: Bearer $TOKEN"
```

### 5.1 权限与健康中心（只读）

```bash
curl -fsS -H "$AUTH" "$BASE/auth/me"
curl -fsS -H "$AUTH" "$BASE/financehealth/findings" -o /tmp/financehealth.json
```

验收点：

- `/auth/me` 返回 `permissions`；管理员含通配权限。
- `/zzz-asset/financehealth/findings` 返回 200，响应 `data` 包含 `categories`、`findings` 数组、`summary`（`critical/error/warning/info/total/open/dismissed`）。
- 记录 `summary` 与首批 finding；只读检查不写业务数据。若发现真实账务/投资/保险等问题，按 finding 的 `navigate_to` 和业务流程处理，不直接改库。

### 5.2 备份模块目录与指标质量（只读）

```bash
curl -fsS -H "$AUTH" "$BASE/backup/modules"
curl -fsS -H "$AUTH" "$BASE/zzz-ia/analytics/returns" -o /tmp/ia-returns.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/analytics/risk" -o /tmp/ia-risk.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/analytics/attribution" -o /tmp/ia-attribution.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/import/review/batches?page=1&page_size=5" -o /tmp/ia-import-batches.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/import/review/rows?status=needs_review&page=1&page_size=5" -o /tmp/ia-import-review-rows.json
curl -fsS -H "$AUTH" "$BASE/zzz-asset/fx-rates/providers" -o /tmp/asset-fx-providers.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/quotes/providers" -o /tmp/ia-quote-providers.json
curl -fsS -H "$AUTH" "$BASE/zzz-asset/fx-rates/resolve?base=USD&quote=CNY&date=$(date +%F)&max_stale_days=7" -o /tmp/asset-fx-resolve.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/assets?page=1&page_size=5" -o /tmp/ia-assets.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/lots?page=1&page_size=5" -o /tmp/ia-lots.json
curl -fsS -H "$AUTH" "$BASE/zzz-ia/lots?method=fifo&page=1&page_size=5" -o /tmp/ia-lots-fifo.json
curl -fsS -H "$AUTH" "$BASE/zzz-goals?page=1&page_size=5" -o /tmp/goals.json
curl -fsS -H "$AUTH" "$BASE/zzz-wealth/overview" -o /tmp/wealth-overview.json
curl -fsS -H "$AUTH" "$BASE/zzz-rebalance/profiles?page=1&page_size=5" -o /tmp/rebalance-profiles.json
curl -fsS -H "$AUTH" "$BASE/zzz-asset/budget-groups" -o /tmp/budget-groups.json
curl -fsS -H "$AUTH" "$BASE/zzz-asset/spending-insights?months=6&top_n=10" -o /tmp/spending-insights.json
curl -fsS -H "$AUTH" "$BASE/zzz-observability/status" -o /tmp/observability-status.json
curl -fsS -H "$AUTH" "$BASE/zzz-observability/alerts" -o /tmp/observability-alerts.json
curl -fsS -H "$AUTH" "$BASE/zzz-observability/metrics" -o /tmp/observability-metrics.txt
curl -fsS -H "$AUTH" "$BASE/zzz-asset/reconciliation" -o /tmp/asset-reconciliation.json
```

验收点：

- `/backup/modules` 返回 `modules`，包含 `asset`、`finance`、`ia`、`food`、`development`、`auth`、`system` 等。
- `/analytics/returns` 与 `/analytics/risk` 响应新增 `metrics`、`data_quality`、`warnings`、`as_of`、`method`；收益含 `xirr_window`，风险含 `annualized_window`、`drawdown_detail`；N/A 指标为 `value:null` 且带 `na_reason`。
- `/analytics/attribution` 响应包含 `deposits_cny/withdrawals_cny/transfers_net_cny/net_external_flow_cny/total_pnl_cny`、`components`（`dividends/realized/unrealized/fx/fees/taxes/residual`）、`currencies[]`、`metrics`、`residual_exceeded` 与 `data_quality`；核对分项+残差之和等于 `total_pnl_cny`。
- `/import/review/batches` 与 `/import/review/rows` 返回 200 及分页 `{items,has_more,total,page,page_size}`；`rows` 默认返回 `needs_review` 行，支持 `batch_id/account_id/status`（`all` 查看全部）；确认/忽略/修正重导接口已上线（`POST /import/review/rows/:id/confirm|ignore|reimport`）。如需生产写入验证，仅使用 `UATPROD-` 前缀账户/标的并验证后经 API 清理交易/账户；导入批次与行作为审计记录保留，清理前与管理员确认。
- `/zzz-asset/fx-rates/providers` 返回 3 个默认 FX Provider（`open-er-api/sina/frankfurter`）的优先级、启用、断路器状态与统计；`/zzz-ia/quotes/providers` 返回 `eastmoney/tencent/fund` 同上。
- `/zzz-asset/fx-rates/resolve` 返回 `rate/rate_date/source/derivation/path/stale/age_days/max_stale_days/warnings`；可额外验证 `base=GBX&quote=CNY`（GBp/GBX 归一化）与 `base=CNY&quote=USD`（反向）。
- `/zzz-ia/assets` 返回标的包含 `canonical_ticker/mic/asset_class/region/provider_symbols`；创建/更新接口同样支持这些字段并自动补齐默认值。
- `/zzz-ia/lots` 返回批次列表与 `summary`（open/closed 批次、未平份额/成本、累计已实现净收益），支持 `method=fifo|lifo|hifo` 过滤；`POST /zzz-ia/tasks/backfill-lots` 返回 `validated=true` 且 `errors=[]`。
- WFO-18 验收：账户 `cost_method` 支持 `wa/wac/fifo/lifo/hifo`；`stock_split`/`bonus_shares`/`dividend_reinvest` 更新后批次与持仓份额/成本一致；`POST /zzz-ia/transfers` 生成共享 `transfer_group_id` 的两条流水且不产生已实现收益（生产写入验收如需执行，仅使用 `UATPROD-` 测试账户/标的并在验收后清理）。
- WFO-20/21 验收：`/zzz-asset/goals` 返回 200 且包含 `items/total/summary`；`/auth/me` 权限含 `goals.read`（editor 另含 `goals.create/update/delete`）；可用 `UATPROD-` 前缀目标执行创建、`PUT /zzz-goals/:id/shares` 绑定账户份额、`GET /zzz-goals/:id/projection` 与 `GET /zzz-goals/:id/export.csv` 并核对 `Content-Type: text/csv`，验收后 `DELETE /zzz-goals/:id` 清理；不得使用非测试前缀写入生产业务数据。
- WFO-23 验收：`/zzz-asset/wealth/overview` 返回 200，`data` 含 `totals/assets/investments/reconciliation/metrics/data_quality/warnings`；关联 IA 包装账户不重复计入 `assets.total_assets`；`totals.total_assets = assets.total_assets + investments.total_value_cny`、`totals.net_worth = totals.total_assets - totals.total_liabilities`；`/auth/me` 权限含 `wealth.read`（editor/viewer）。
- WFO-25 验收：`/zzz-asset/rebalance/profiles` 返回 200；`/auth/me` 权限含 `rebalance.read`（editor 另含 `rebalance.create/update/delete`）；资产账户/条目接口返回 `asset_class`；如需写入验收仅使用 `UATPROD-` 前缀配置模型并 `PUT /profiles/:id/targets` 验证目标合计 100% 校验后 `DELETE /profiles/:id` 清理。
- WFO-26 验收：使用 `UATPROD-` 配置模型与目标权重调用 `GET /zzz-rebalance/profiles/:id/worksheet?as_of=YYYY-MM-DD`，检查 `rows` 含 `current_percent/target_percent/deviation_percent/breach/action/trade_amount_cny` 且 `total_value_cny` 与 `metrics.total_value` 一致；`GET .../worksheet.csv` 返回 `Content-Type: text/csv` 且首行为约定表头；`POST .../drafts` 保存草案后 `GET .../drafts`、`GET /zzz-rebalance/drafts/:id` 可查、`DELETE /zzz-rebalance/drafts/:id` 可删，验收后清理测试配置模型。
- WFO-31 验收：`GET /api/v1/integration/actions` 返回动作清单包含 `finance.health.findings`、`goals.list`、`wealth.overview`、`rebalance.worksheet`、`backup.modules.list` 等；使用具备 `owner:read` 的 API Key 调用 MCP `tools/list`/`tools/call` 验证只读动作与工具名转换；写动作验收仅使用 `UATPROD-` 数据并核对集成动作审计日志（动作名、调用者、AuthMethod/API Key、结果、耗时）。
- WFO-28/29 验收：`GET /zzz-asset/budget-groups` 与 `GET /zzz-asset/spending-insights` 返回 200；使用 `UATPROD-` 前缀预算组验证分类项替换、`GET /budget-groups/:id/plan?period_key=YYYY-MM`（覆盖/结转/支出/使用率）、`PUT/DELETE .../overrides/:period_key`、`POST .../copy` 并对测试数据清理；不得使用非测试前缀写入生产业务数据。
- WFO-32 验收：`GET /zzz-observability/status` 返回 200 且 `status/status fields` 正常；`GET /zzz-observability/metrics` 返回 Prometheus 文本并包含 `go_backend_core_observability_*` 指标；调度任务列表应出现 `observability_alert_scan`（active，15m）；`/auth/me` 权限含 `observability.read`（editor 另含 `observability.update`）；如需验证告警投递，配置标签 `observability` 的 Webhook 后调用 `POST /zzz-observability/alerts/scan`，确认返回 `alerts_sent` 与 `/ops/observability/alerts` 中 `webhook_sent/last_sent_at`，并注意 12h 冷却去重。
- WFO-19 验收：`GET /zzz-ia/lots?page=1&page_size=5` 的 `items[]` 包含 `account_name/asset_code/asset_name`，且带 `method`/`status` 筛选时 `summary` 按筛选统计；部署前端 `2e0da37` 后真实页面打开 IA →「成本批次」Tab，验证筛选/分页/汇总与回填按钮权限显隐（回填写验收仅用测试数据）。
- WFO-13 验收：`GET /zzz-ia/import/review/batches` 与 `/rows` 返回 200；导入响应包含 `batch_id/pending_review`；部署前端 `631c348` 后真实页面打开 IA →「数据与任务」→「导入待复核」，验证批次/状态/账户筛选、确认导入（含 `duplicate` 提示）、忽略备注与修正重导，导入结果页「去复核」跳转可用；写入验收仅使用测试数据并清理。
- WFO-22 验收：部署前端 `c823df7` 后真实页面打开侧边栏「理财目标」，验证列表汇总/筛选、`UATPROD-` 目标创建/编辑/删除、账户份额编辑与估值明细、三情景投影（含里程碑/曲线/月度表与 `as_of/months`）、CSV 导出下载，以及 admin 与 viewer/editor 权限按钮显隐；验收后清理 `UATPROD-` 目标并在 API 确认无残留。
- WFO-24 验收：部署前端 `820a309` 后真实页面仪表盘显示统一财富总览卡片（`wealth.read` 权限），点击进入「财富总览」验证主体筛选、汇总指标与一致性、资产维度拆分/缺汇率提示、关联对账/投资账户/指标质量下钻，以及无 `wealth.read` 用户卡片与菜单隐藏；核对页面数值与 `GET /zzz-wealth/overview` 一致。
- WFO-30 验收：部署前端 `59c1d45` 后真实页面打开资产 →「预算」，验证预算组月度计划页签（`UATPROD-` 预算组创建/编辑/分类项/单月覆盖/复制月份/删除、计划表结转与使用率）、支出洞察页签（主体/月份/月数/TopN 筛选与数据展示）及旧版页签按需加载；写入验收仅使用 `UATPROD-` 前缀测试数据并清理。
- WFO-05 验收：部署前端 `971c02e` 后真实页面仪表盘显示财务健康摘要卡片（`finance.health.read` 权限），点击进入「财务健康」验证分类/级别筛选、显示已忽略、立即检查、忽略备注、自动修复按钮与忽略记录，以及无 `finance.health.update` 用户不显示写操作按钮；生产写操作仅针对测试数据并清理。
- WFO-27 验收：部署前端 `547f7eb` 后真实页面打开侧边栏「资产再平衡」，验证三步：创建/编辑/删除 `UATPROD-` 配置模型；编辑目标权重并验证合计 100% 校验与保存；计算工作表（含 `as_of`）、检查偏离/触发/买卖建议、导出 CSV、保存草案/查看快照/删除草案；核对 viewer 仅只读、editor 可写，验收后清理 `UATPROD-` 数据。
- WFO-11 验收：真实页面打开 IA →「收益与风险」→「绩效归因」，验证账户/日期筛选、期初/期末资产与净外部流/总损益/残差容差、分项卡片与恒等式校验、分币种表格与 FX 影响、指标质量契约及 warnings/na_reason；核对页面数值与 `GET /zzz-ia/analytics/attribution` 一致；同时验证财务健康 finding「跳转处理」能进入对应模块页面。
- WFO-15 验收：真实页面打开 IA →「标的管理」，验证列表展示规范标识/MIC/分类/地区；编辑 `UATPROD-` 标的维护 canonical_ticker/MIC/asset_class/region 与 provider_symbols 覆盖（保存后回读），清空覆盖后确认 provider_symbols 被清除；核对接口返回值与页面一致，验收后清理测试标的。
- WFO-14/16 验收：真实页面打开侧边栏「市场数据源」，验证 FX Provider 表格与 `GET /zzz-asset/fx-rates/providers` 一致、调整启用/优先级后回读（`asset.fx.update`）、行情 Provider 健康表、FX 解析器（含 GBX→USD 归一化、反向/传递路径、`date` 与 `max_stale_days`、过期与警告展示）；同时从 IA 汇率页点击「数据源与解析」能进入该页面。
- WFO-32 前端验收：部署前端 `7175d6f` 后真实页面打开侧边栏「可观测性」，验证状态卡片、警告与失败备份明细、告警状态列表（limit 切换）、Prometheus 指标文本；配置标签 `observability` 的 Webhook 后点击「立即扫描告警」验证扫描结果提示与列表 `webhook_sent/last_sent_at`；核对 viewer 不显示扫描按钮、editor/admin 可扫描。
- WFO-08/09 前端验收：管理员真实页面打开侧边栏「备份与恢复演练」，验证模块目录、创建小范围/全量导出任务并刷新至成功、任务详情与 report、manifest/data 临时地址获取；点击「用于演练」填充 manifest_key 后执行只读 dry-run 并核对报告（`ok=true`、checksum/migration 兼容、字段差异/警告）；生产演练需在维护/备份窗口进行并记录模板报告。
- WFO-31 前端验收：真实页面打开集成管理 →「动作目录」，核对 `GET /api/v1/integration/actions` 返回的动作均展示（含 financehealth/goals/wealth/rebalance/observability/backup），按作用域/类型/关键词筛选可用，mutating 与 MCP 工具名/参数 Schema 正确；生产 API Key MCP `tools/list`/`tools/call` 与动作审计按原验收执行。
- `/zzz-asset/reconciliation` 响应新增 `metrics`（含 `difference`）与顶层质量字段。

### 5.3 模块化导出与恢复 dry-run（可作为恢复演练证据）

该步骤会写入运维任务记录 `zzz_backup_job` 并在 RustFS 生成导出产物，不属于业务测试数据；建议在维护窗口执行，并记录任务 ID 与报告。

```bash
# 先创建本次导出任务（示例为 auth；全量导出可传 {"modules":[]}）
curl -fsS -X POST -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"modules":["auth"]}' "$BASE/backup/exports"
# 假设返回 data.id 为 JOB_ID：
curl -fsS -H "$AUTH" "$BASE/backup/jobs/$JOB_ID" -o /tmp/backup-job.json
# 轮询直到 status=success；取 manifest_key 后执行只读恢复演练：
curl -fsS -X POST -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"manifest_key":"backup/exports/<JOB_ID>/manifest.json"}' \
  "$BASE/backup/restore/dry-run" -o /tmp/restore-dry-run.json
```

验收点：

- `GET /backup/jobs/$JOB_ID` 状态从 `pending` → `running` → `success`，包含 `manifest_key/data_key/checksum/total_tables/total_rows/total_size`。
- `POST /backup/restore/dry-run` 返回 `report.checksum_verified=true`、`report.migration_compatible=true`、`report.ok=true`（若目标库缺表/缺列/迁移版本落后，`report.ok=false` 并给出 issues，应先排查）。
- 按 `docs/plans/production-backup-restore-drill-template.md` 记录导出任务、dry-run 报告与备份 SHA256。
- 如需全量导出，建议在维护窗口以 `{"modules":[]}` 执行并关注内存/磁盘与 RustFS 产物大小；生成的任务/产物作为演练证据保留，清理前需确认不影响审计记录。

### 5.4 若需写入测试数据

- 生产业务数据测试只允许使用 `UATPROD-` 前缀的临时数据，验证后经 API 删除并复查残留为 0。
- 不直连生产数据库改业务数据；本次接口验收默认不创建任何 `UATPROD-` 测试数据。

## 6. 生产项目管理进度补写

生产恢复后，按 `docs/plans/wf-opt-progress-2026-12-16.md` 补写此前未能写入的任务进度（WFO-01/02/03/04/06/07/08/09/10），并将已验证条目推进到 review/done；未验收的不得标记完成。

## 7. 失败处理与回滚

1. 查看后端日志：`docker compose -f deploy/runtime/docker-compose.yml logs --tail=200 backend`。
2. 代码回滚（迁移 032/033 仅新增表/权限结构，可保留；不要无备份删除新表）：
   ```bash
   cd /opt/allinost/Go-Backend-Core
   git checkout fe2b398   # 本次 WF-OPT 之前的基线提交
   cd deploy/runtime
   docker compose --profile build run --rm backend-build
   docker compose up -d --force-recreate backend
   ```
   确认恢复后切回 `git checkout feature-V3`。
3. 数据回滚仅在确认发生业务数据损坏时执行，按现有生产恢复流程使用第 1 节备份与 `scripts/pg-restore.sh`（`CONFIRM_RESTORE=YES`）；先停止写入或进入维护模式，并由操作人复核备份 SHA256。
4. 迁移 032/033 若只应用部分，查看 `GET /api/v1/migrate/schema/migrations` 的 applied/pending 状态，不要重复手工执行已应用版本。

## 8. 已知未完成项（不要误判为本次更新失败）

- 生产 Webhook 配置仍无 `scheduler` 标签活跃配置，调度失败告警需在 Webhook 中给接收渠道添加 `scheduler` 标签后才会实际投递。
- PG 集成测试（`TestFinanceHealthCheckersPostgres`、`TestPostgresJobStoreCRUD`）与真实生产演练需在生产网络恢复后补跑并记录结果；本手册中的接口验收与 dry-run 可作为生产证据。
- 本轮未重新构建前端；健康中心/备份模块的前端页面与后续阶段（Goals、配置再平衡、导入待复核增强等）按后续任务推进。
